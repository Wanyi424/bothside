package remote

import (
	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/proc"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Files 与 Mutagen 使用同一 SSH 目标或 Docker 容器，目录参数不拼入脚本。
type Files struct{ SSH *SSH }

func (f Files) Run(ctx context.Context, d config.Device, script string, args ...string) ([]byte, error) {
	if d.Method != "docker" {
		if f.SSH == nil {
			return nil, errors.New(i18n.T(ctx, "未安装 OpenSSH 客户端", "The OpenSSH client is not installed."))
		}
		return f.SSH.Run(ctx, d.SSHAddress(), script, args...)
	}
	exe, err := exec.LookPath("docker")
	if err != nil {
		return nil, errors.New(i18n.T(ctx, "找不到 Docker 客户端", "The Docker client could not be found."))
	}
	argv := []string{"exec", "-i"}
	if d.User != "" {
		argv = append(argv, "--user", d.User)
	}
	argv = append(argv, d.Alias, "sh", "-s", "--")
	cmd := proc.Command(ctx, exe, append(argv, args...)...)
	var out, stderr bytes.Buffer
	cmd.Stdin = strings.NewReader(script + "\n")
	cmd.Script = script
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf(i18n.From(ctx).T("无法访问容器 %s：%w %s", "Could not access the container %s: %w %s"), d.Alias, err, strings.TrimSpace(stderr.String()))
	}
	return out.Bytes(), nil
}
