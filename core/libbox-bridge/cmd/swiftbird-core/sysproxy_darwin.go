//go:build darwin

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
)

var (
	macProxyMu          sync.Mutex
	modifiedMacServices []string
)

var macBypassDomains = []string{
	"localhost",
	"127.0.0.1",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"43.131.56.208",
	"*.local",
}

func hideConsoleWindow(_ *exec.Cmd) {}

func isWindowsAdmin() bool {
	return os.Geteuid() == 0
}

func listMacNetworkServices() ([]string, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil, fmt.Errorf("list mac network services: %w", err)
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "An asterisk") || strings.HasPrefix(s, "*") {
			continue
		}
		services = append(services, s)
	}
	return services, nil
}

// ApplySystemProxy safely toggles macOS HTTP/HTTPS/SOCKS system proxy via networksetup
// and tracks modified services so Stop/shutdown restores clean state.
func ApplySystemProxy(enable bool, proxyServer string) error {
	macProxyMu.Lock()
	defer macProxyMu.Unlock()

	if enable {
		host, port, err := net.SplitHostPort(proxyServer)
		if err != nil {
			return fmt.Errorf("invalid proxy server %q: %w", proxyServer, err)
		}
		services, err := listMacNetworkServices()
		if err != nil {
			return err
		}
		var modified []string
		var lastErr error
		for _, svc := range services {
			cmds := [][]string{
				{"-setwebproxy", svc, host, port},
				{"-setsecurewebproxy", svc, host, port},
				{"-setsocksfirewallproxy", svc, host, port},
				{"-setwebproxystate", svc, "on"},
				{"-setsecurewebproxystate", svc, "on"},
				{"-setsocksfirewallproxystate", svc, "on"},
			}
			ok := true
			for _, args := range cmds {
				if err := exec.Command("networksetup", args...).Run(); err != nil {
					lastErr = err
					ok = false
					break
				}
			}
			if ok {
				bypassArgs := append([]string{"-setproxybypassdomains", svc}, macBypassDomains...)
				_ = exec.Command("networksetup", bypassArgs...).Run()
				modified = append(modified, svc)
			}
		}
		modifiedMacServices = modified
		if len(modified) == 0 && lastErr != nil {
			return fmt.Errorf("enable macOS proxy: %w", lastErr)
		}
		return nil
	}

	targets := modifiedMacServices
	if len(targets) == 0 {
		if svcs, err := listMacNetworkServices(); err == nil {
			targets = svcs
		}
	}
	var firstErr error
	for _, svc := range targets {
		for _, flag := range []string{"-setwebproxystate", "-setsecurewebproxystate", "-setsocksfirewallproxystate"} {
			if err := exec.Command("networksetup", flag, svc, "off").Run(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	modifiedMacServices = nil
	return firstErr
}
