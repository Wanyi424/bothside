package tailscale

import (
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/proc"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
)

// Connect 仅由本机用户点击连接后调用。登录 URL 直接交给本机浏览器，不进入操作日志或事件流。
func Connect(ctx context.Context, open func(string) error) error {
	cli, err := FindCLI()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := proc.Command(ctx, cli, "up", "--json")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = readLogin(ctx, out, open)
	if err != nil {
		cancel()
	}
	status := cmd.Wait()
	if err != nil {
		return err
	}
	if status != nil {
		return errors.New(i18n.T(ctx, "连接未完成，请在本机 Tailscale 客户端检查登录状态", "Connection incomplete. Check that you’re signed in to Tailscale on this PC."))
	}
	return nil
}
func readLogin(ctx context.Context, r io.Reader, open func(string) error) error {
	dec := json.NewDecoder(r)
	for {
		var result struct{ AuthURL, Error string }
		err := dec.Decode(&result)
		if err == io.EOF {
			return nil
		}
		if err != nil || result.Error != "" {
			return errors.New(i18n.T(ctx, "连接失败，请在 Tailscale 客户端检查登录状态", "Connection failed. Check that you’re signed in to Tailscale."))
		}
		if result.AuthURL != "" {
			u, e := url.Parse(result.AuthURL)
			if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || open == nil {
				return errors.New(i18n.T(ctx, "请在本机 Tailscale 客户端完成登录", "Finish signing in to Tailscale on this PC."))
			}
			ops.From(ctx).Step(i18n.T(ctx, "在本机浏览器完成 Tailscale 登录", "Finish signing in to Tailscale in your browser on this PC."))
			if open(u.String()) != nil {
				return errors.New(i18n.T(ctx, "无法打开浏览器，请在 Tailscale 客户端登录", "Could not open the browser. Sign in through the Tailscale app."))
			}
		}
	}
}
