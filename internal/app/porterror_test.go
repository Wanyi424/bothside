package app

import (
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
)

func listenError(code syscall.Errno) error {
	return &net.OpError{Op: "listen", Net: "tcp", Err: os.NewSyscallError("bind", code)}
}

func TestPortErrorMessage(t *testing.T) {
	const cfg, logFile = `C:\Users\a\AppData\Roaming\bothside\config.yaml`, `C:\Users\a\AppData\Local\bothside\logs\bothside.log`

	tests := []struct {
		name string
		err  error
		want []string
	}{
		{"端口被占用", listenError(wsaeaddrinuse), []string{"错误码 10048", "已被占用", "netstat 也看不到"}},
		{"端口被系统禁止", listenError(wsaeacces), []string{"错误码 10013", "系统保留的端口范围"}},
		{"其他错误", errors.New("something odd"), []string{"something odd", "原因不明"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msg := portErrorMessage("127.0.0.1:27820", 27820, tc.err, cfg, logFile)
			common := []string{"127.0.0.1:27820", "netstat -ano | findstr :27820", "excludedportrange", cfg, logFile, "port: 27821"}
			for _, s := range append(common, tc.want...) {
				if !strings.Contains(msg, s) {
					t.Errorf("提示内容缺少 %q：\n%s", s, msg)
				}
			}
		})
	}
}
