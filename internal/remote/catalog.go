package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/proc"
	"bothside/internal/sshconf"
)

var (
	hostPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
	userPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*[$]?$`)
)

func ValidHost(name string) bool { return len(name) <= 253 && hostPattern.MatchString(name) }
func ValidUser(name string) bool { return userPattern.MatchString(name) }

// DockerHosts 只读取当前 Docker 上下文中的运行容器，使用容器名而非镜像名发起同步。
func DockerHosts(ctx context.Context) ([]config.Device, error) {
	exe, err := exec.LookPath("docker")
	if err != nil {
		return nil, errors.New(i18n.T(ctx, "找不到 Docker 客户端", "The Docker client could not be found."))
	}
	var out, stderr bytes.Buffer
	cmd := proc.Command(ctx, exe, "ps", "--format", "{{.Names}}\t{{.Image}}")
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	cmd.QuietStdout = true
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s", i18n.F(ctx, "请确认 Docker 已启动：%s", "Make sure Docker is running: %s", strings.TrimSpace(stderr.String())))
	}
	var list []config.Device
	for _, line := range strings.Split(out.String(), "\n") {
		name, image, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && sshconf.CheckAlias(name) == nil {
			list = append(list, config.Device{Name: name, Host: image, Alias: name, OS: "docker", Method: "docker"})
		}
	}
	return list, nil
}
