package wizard

import (
	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/system"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type temporaryUser struct {
	fakeSystem
	home string
}

func (u temporaryUser) User() (system.User, error) { return system.User{Home: u.home}, nil }

// 回环 SSH 测试只应答握手、认证和一次公钥安装请求，不执行任何系统命令。
func TestConfirmBeforeAuthorization(t *testing.T) {
	server, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	password := rand.Text()
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		attempts.Add(1)
		if c.User() != "user" || string(p) != password {
			return nil, os.ErrPermission
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	installed := make(chan string, 1)
	go func() {
		for {
			conn, e := server.Accept()
			if e != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			client, chans, reqs, e := ssh.NewServerConn(conn, cfg)
			if e != nil {
				conn.Close()
				continue
			}
			go ssh.DiscardRequests(reqs)
			for ch := range chans {
				stream, requests, e := ch.Accept()
				if e != nil {
					break
				}
				req, ok := <-requests
				if ok && req.Type == "exec" {
					var command struct{ Value string }
					_ = ssh.Unmarshal(req.Payload, &command)
					installed <- command.Value
					req.Reply(true, nil)
					stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				}
				stream.Close()
			}
			client.Close()
		}
	}()
	home := t.TempDir()
	w := Wizard{System: temporaryUser{home: home}}
	d := config.Device{ID: "host-sample", Host: "127.0.0.1", Port: uint16(server.Addr().(*net.TCPAddr).Port), Method: "ssh", User: "user"}
	fp, err := HostFingerprint(ctx, d.Host, d.Port)
	if err != nil || fp != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatal(fp, err)
	}
	if err := w.PrepareHost(ctx, &d, "changed", true, password); err == nil || attempts.Load() != 0 {
		t.Fatal("sent credentials before confirmation")
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh")); !os.IsNotExist(err) {
		t.Fatal("changed local SSH files before confirmation")
	}
	if err := w.PrepareHost(ctx, &d, fp, true, password); err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 1 {
		t.Fatal("unexpected password use")
	}
	select {
	case cmd := <-installed:
		if strings.Contains(cmd, password) || !strings.Contains(cmd, "ssh-ed25519") {
			t.Fatal("unexpected key installation")
		}
	case <-ctx.Done():
		t.Fatal("no key installation")
	}
	for _, name := range []string{"known_hosts", "config"} {
		data, err := os.ReadFile(filepath.Join(home, ".ssh", name))
		if err != nil || strings.Contains(string(data), password) || !strings.Contains(string(data), strconv.Itoa(int(d.Port))) {
			t.Fatal("invalid SSH entry", name, err)
		}
	}
	if err := trustHost(filepath.Join(home, ".ssh", "known_hosts"), server.Addr().String(), signer.PublicKey(), i18n.Zh); err != nil {
		t.Fatal(err)
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	changed, _ := ssh.NewPublicKey(pub)
	if err := trustHost(filepath.Join(home, ".ssh", "known_hosts"), server.Addr().String(), changed, i18n.Zh); err == nil {
		t.Fatal("replaced known identity")
	}
}
