//go:build !windows

package tailscale

import "os/exec"

// FindCLI 在其他系统上只查 PATH，用于开发和测试。
func FindCLI() (string, error) {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p, nil
	}
	return "", ErrNotInstalled
}
