//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"syscall"
)

var (
	modWininet            = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOption = modWininet.NewProc("InternetSetOptionW")
	modShell32            = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdmin     = modShell32.NewProc("IsUserAnAdmin")
)

const (
	internetOptionSettingsChanged = 39
	internetOptionRefresh         = 37
)

func hideConsoleWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func isWindowsAdmin() bool {
	ret, _, _ := procIsUserAnAdmin.Call()
	return ret != 0
}

func notifyWinInetProxyChanged() {
	_, _, _ = procInternetSetOption.Call(0, internetOptionSettingsChanged, 0, 0)
	_, _, _ = procInternetSetOption.Call(0, internetOptionRefresh, 0, 0)
}

// ApplySystemProxy safely toggles Windows per-user WinINET proxy and immediately notifies running apps.
func ApplySystemProxy(enable bool, proxyServer string) error {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	if enable {
		c1 := exec.Command("reg", "add", key, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "1", "/f")
		hideConsoleWindow(c1)
		if err := c1.Run(); err != nil {
			return fmt.Errorf("enable windows proxy: %w", err)
		}
		c2 := exec.Command("reg", "add", key, "/v", "ProxyServer", "/t", "REG_SZ", "/d", proxyServer, "/f")
		hideConsoleWindow(c2)
		if err := c2.Run(); err != nil {
			return fmt.Errorf("set windows proxy server: %w", err)
		}
		c3 := exec.Command("reg", "add", key, "/v", "ProxyOverride", "/t", "REG_SZ", "/d", "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;43.131.56.208;<local>", "/f")
		hideConsoleWindow(c3)
		_ = c3.Run()
		notifyWinInetProxyChanged()
		return nil
	}
	c := exec.Command("reg", "add", key, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "0", "/f")
	hideConsoleWindow(c)
	err := c.Run()
	notifyWinInetProxyChanged()
	return err
}
