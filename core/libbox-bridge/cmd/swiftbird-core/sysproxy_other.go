//go:build !windows && !darwin

package main

import "os/exec"

func hideConsoleWindow(_ *exec.Cmd) {}

func isWindowsAdmin() bool { return true }

// ApplySystemProxy is a no-op placeholder on non-Windows targets.
func ApplySystemProxy(_ bool, _ string) error { return nil }
