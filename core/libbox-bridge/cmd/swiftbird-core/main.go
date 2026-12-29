package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/swiftbird/ai-vpn-system/core/libbox-bridge/envelope"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// swiftbird-core runs as a local privileged helper/service on Windows/macOS.
// The Flutter UI talks to it via loopback IPC so daily connect/disconnect requires zero UAC prompts,
// and decrypted sing-box configurations are piped directly to stdin without touching disk.
type CoreManager struct {
	mu            sync.Mutex
	singBoxBin    string
	running       bool
	mode          string
	sessionID     string
	startedAt     time.Time
	cmd           *exec.Cmd
	exited        chan error
	lastError     string
	engineState   string // real_singbox | managed_stub
	proxyModified bool
	clashAPIAddr  string
	statsClient   *http.Client
}

// pickFreeLoopbackPort finds an available TCP port on 127.0.0.1 for sing-box's local Clash stats API.
func pickFreeLoopbackPort() string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return ""
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

const coreProtocolVersion = 2

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func resolveRuntimeDataDir() string {
	if base, err := os.UserConfigDir(); err == nil && strings.TrimSpace(base) != "" {
		dir := filepath.Join(base, "SwiftBird")
		if err := os.MkdirAll(dir, 0o755); err == nil {
			return dir
		}
	}
	dir := filepath.Join(os.TempDir(), "swiftbird")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// prepareRuntimeConfig injects loopback Clash stats API and forces experimental.cache_file.path
// into a persistent writable OS user directory so overwriting .app/.exe never fails on cache.db.
func prepareRuntimeConfig(plaintext []byte, addr, dataDir string) []byte {
	var cfg map[string]any
	if err := json.Unmarshal(plaintext, &cfg); err != nil {
		return plaintext
	}
	exp, ok := cfg["experimental"].(map[string]any)
	if !ok || exp == nil {
		exp = make(map[string]any)
	}
	if addr != "" {
		clash, ok := exp["clash_api"].(map[string]any)
		if !ok || clash == nil {
			clash = make(map[string]any)
		}
		if existing, _ := clash["external_controller"].(string); strings.TrimSpace(existing) == "" {
			clash["external_controller"] = addr
		}
		exp["clash_api"] = clash
	}
	if cf, ok := exp["cache_file"].(map[string]any); ok && cf != nil {
		if enabled, _ := cf["enabled"].(bool); enabled {
			rawPath, _ := cf["path"].(string)
			if strings.TrimSpace(rawPath) == "" || !filepath.IsAbs(rawPath) {
				cf["path"] = filepath.Join(dataDir, "cache.db")
			}
			exp["cache_file"] = cf
		}
	}
	cfg["experimental"] = exp
	updated, err := json.Marshal(cfg)
	if err != nil {
		return plaintext
	}
	return updated
}

func cleanSingBoxError(raw string) string {
	return strings.TrimSpace(ansiEscapeRe.ReplaceAllString(raw, ""))
}

func existingClashAPIAddr(plaintext []byte) string {
	var cfg struct {
		Experimental struct {
			ClashAPI struct {
				ExternalController string `json:"external_controller"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	if err := json.Unmarshal(plaintext, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.Experimental.ClashAPI.ExternalController)
}

func (m *CoreManager) StartFromEnvelope(env *envelope.Envelope, clientPrivB64, signingPubB64, sessionID, mode string, applySysProxy bool) error {
	plaintext, err := envelope.OpenInMemory(env, clientPrivB64, signingPubB64)
	if err != nil {
		return err
	}
	if !json.Valid(plaintext) {
		return err
	}

	if mode == "tun" && !isWindowsAdmin() {
		return fmt.Errorf("NEED_ADMIN: 开启虚拟网卡 (TUN) 模式需要管理员权限")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()

	if path, err := exec.LookPath(m.singBoxBin); err == nil {
		dataDir := resolveRuntimeDataDir()
		clashAddr := existingClashAPIAddr(plaintext)
		if clashAddr == "" {
			clashAddr = pickFreeLoopbackPort()
		}
		runConfig := prepareRuntimeConfig(plaintext, clashAddr, dataDir)
		cmd := exec.Command(path, "run", "-c", "stdin")
		cmd.Dir = dataDir
		hideConsoleWindow(cmd)
		cmd.Stdin = bytes.NewReader(runConfig)
		var stderrBuf syncBuffer
		cmd.Stderr = &stderrBuf
		if err := cmd.Start(); err != nil {
			m.lastError = err.Error()
			return err
		}
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()

		ready := false
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case err := <-exited:
				msg := cleanSingBoxError(stderrBuf.String())
				if msg == "" && err != nil {
					msg = err.Error()
				}
				m.lastError = msg
				return fmt.Errorf("sing-box exited: %s", msg)
			default:
			}
			conn, err := net.DialTimeout("tcp", "127.0.0.1:17890", 150*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				ready = true
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if !ready {
			_ = cmd.Process.Kill()
			detail := cleanSingBoxError(stderrBuf.String())
			if detail != "" {
				m.lastError = fmt.Sprintf("sing-box did not open 127.0.0.1:17890 in time: %s", detail)
			} else {
				m.lastError = "sing-box did not open 127.0.0.1:17890 in time"
			}
			return fmt.Errorf("%s", m.lastError)
		}
		m.cmd = cmd
		m.exited = exited
		m.engineState = "real_singbox"
		m.clashAPIAddr = clashAddr
		if applySysProxy && mode == "system_proxy" {
			if err := ApplySystemProxy(true, "127.0.0.1:17890"); err == nil {
				m.proxyModified = true
			}
		}
		// Keep watching sing-box after startup so unexpected exits update /status instead of lying running=true.
		go func(procCmd *exec.Cmd, doneCh chan error, errBuf *syncBuffer) {
			waitErr := <-doneCh
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.cmd != procCmd {
				return
			}
			if m.proxyModified {
				_ = ApplySystemProxy(false, "")
				m.proxyModified = false
			}
			msg := cleanSingBoxError(errBuf.String())
			if msg == "" && waitErr != nil {
				msg = waitErr.Error()
			}
			if msg == "" {
				msg = "sing-box 进程已意外退出"
			} else {
				msg = "sing-box 进程已退出: " + msg
			}
			m.cmd = nil
			m.exited = nil
			m.running = false
			m.sessionID = ""
			m.clashAPIAddr = ""
			m.lastError = msg
		}(cmd, exited, &stderrBuf)
	} else {
		// Allows end-to-end UI & IPC testing even before bundling sing-box.exe
		m.engineState = "managed_stub"
	}

	m.running = true
	m.mode = mode
	m.sessionID = sessionID
	m.startedAt = time.Now().UTC()
	m.lastError = ""
	return nil
}

func (m *CoreManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *CoreManager) stopLocked() {
	if m.proxyModified {
		_ = ApplySystemProxy(false, "")
		m.proxyModified = false
	}
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
		if m.exited != nil {
			select {
			case <-m.exited:
			case <-time.After(2 * time.Second):
			}
		} else {
			_ = m.cmd.Wait()
		}
	}
	m.cmd = nil
	m.exited = nil
	m.running = false
	m.sessionID = ""
	m.clashAPIAddr = ""
}

func (m *CoreManager) Stats() map[string]any {
	m.mu.Lock()
	running := m.running
	engineState := m.engineState
	clashAddr := m.clashAPIAddr
	client := m.statsClient
	m.mu.Unlock()

	if !running || engineState != "real_singbox" || clashAddr == "" {
		return map[string]any{"supported": false, "rx_bytes": int64(0), "tx_bytes": int64(0)}
	}
	if client == nil {
		client = &http.Client{Timeout: 800 * time.Millisecond}
	}
	reqCtx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://"+clashAddr+"/connections", nil)
	if err != nil {
		return map[string]any{"supported": false, "rx_bytes": int64(0), "tx_bytes": int64(0)}
	}
	resp, err := client.Do(req)
	if err != nil {
		return map[string]any{"supported": false, "rx_bytes": int64(0), "tx_bytes": int64(0)}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return map[string]any{"supported": false, "rx_bytes": int64(0), "tx_bytes": int64(0)}
	}
	var payload struct {
		DownloadTotal int64 `json:"downloadTotal"`
		UploadTotal   int64 `json:"uploadTotal"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return map[string]any{"supported": false, "rx_bytes": int64(0), "tx_bytes": int64(0)}
	}
	return map[string]any{
		"supported": true,
		"rx_bytes":  payload.DownloadTotal,
		"tx_bytes":  payload.UploadTotal,
	}
}

func (m *CoreManager) Status() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	uptime := int64(0)
	if m.running {
		uptime = int64(time.Since(m.startedAt).Seconds())
	}
	return map[string]any{
		"running":      m.running,
		"engine_state": m.engineState,
		"mode":         m.mode,
		"session_id":   m.sessionID,
		"uptime_sec":   uptime,
		"last_error":   m.lastError,
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:17899", "local IPC listen address")
	singBoxBin := flag.String("singbox", "sing-box", "path to sing-box executable")
	flag.Parse()

	mgr := &CoreManager{
		singBoxBin:  *singBoxBin,
		statsClient: &http.Client{Timeout: 800 * time.Millisecond},
	}
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		selfExe, _ := os.Executable()
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"service":      "swiftbird-core",
			"admin":        isWindowsAdmin(),
			"core_version": coreProtocolVersion,
			"singbox_path": *singBoxBin,
			"exe_path":     selfExe,
			"pid":          os.Getpid(),
		})
	})

	mux.HandleFunc("/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, mgr.Status())
	})

	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, mgr.Stats())
	})

	mux.HandleFunc("/keypair", func(w http.ResponseWriter, _ *http.Request) {
		priv, pub, err := envelope.GenerateX25519KeyPair()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"private_key": priv, "public_key": pub})
	})

	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "POST required"})
			return
		}
		var req struct {
			SessionID     string             `json:"session_id"`
			Mode          string             `json:"mode"`
			ApplySysProxy bool               `json:"apply_sysproxy"`
			ClientPrivKey string             `json:"client_priv_key"`
			SigningPubKey string             `json:"signing_pub_key"`
			Envelope      *envelope.Envelope `json:"envelope"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := mgr.StartFromEnvelope(req.Envelope, req.ClientPrivKey, req.SigningPubKey, req.SessionID, req.Mode, req.ApplySysProxy); err != nil {
			code := http.StatusBadRequest
			errCode := ""
			if strings.HasPrefix(err.Error(), "NEED_ADMIN:") {
				code = http.StatusForbidden
				errCode = "NEED_ADMIN"
			}
			writeJSON(w, code, map[string]any{"error": err.Error(), "code": errCode})
			return
		}
		writeJSON(w, http.StatusOK, mgr.Status())
	})

	mux.HandleFunc("/stop", func(w http.ResponseWriter, _ *http.Request) {
		mgr.Stop()
		writeJSON(w, http.StatusOK, mgr.Status())
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	mux.HandleFunc("/shutdown", func(w http.ResponseWriter, _ *http.Request) {
		mgr.Stop()
		writeJSON(w, http.StatusOK, map[string]any{"stopping": true})
		go func() {
			time.Sleep(150 * time.Millisecond)
			_ = srv.Shutdown(context.Background())
		}()
	})
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		mgr.Stop()
		_ = srv.Shutdown(context.Background())
	}()

	log.Printf("[swiftbird-core] IPC bridge listening on http://%s (sing-box=%s)", *addr, *singBoxBin)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		_ = srv.Shutdown(context.Background())
		log.Fatalf("swiftbird-core error: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
