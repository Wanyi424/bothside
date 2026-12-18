package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/sshconf"
	"bothside/internal/tailscale"
)

// 只在打开相应的添加页时读取目录，不因打开本机面板而启动 Docker 或访问 Tailscale。
func (s *Server) sshHosts() []config.Device {
	if s.opts.System == nil {
		return nil
	}
	user, err := s.opts.System.User()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(user.Home, ".ssh", "config"))
	if err != nil {
		return nil
	}
	var out []config.Device
	seen := map[string]bool{}
	for _, h := range sshconf.Parse(string(data)) {
		key := strings.ToLower(h.Alias)
		if sshconf.CheckAlias(h.Alias) != nil || seen[key] {
			continue
		}
		seen[key] = true
		port := uint16(22)
		if n, err := strconv.ParseUint(h.Port, 10, 16); err == nil && n > 0 {
			port = uint16(n)
		}
		if h.User == "" {
			h.User = user.Name
		}
		out = append(out, config.Device{Name: h.Alias, Alias: h.Alias, Host: h.Target(), User: h.User, Port: port, Method: "ssh", OS: "linux"})
	}
	return out
}
func (s *Server) hostCatalog(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	source := r.URL.Query().Get("method")
	if source == "" {
		source = "ssh"
	}
	online := map[string]bool{}
	var list []config.Device
	var err error
	switch source {
	case "ssh":
		list = s.sshHosts()
	case "tailscale":
		var st tailscale.Status
		st, err = tailscale.ReadStatus(ctx)
		if err == nil && st.BackendState != "Running" {
			err = errors.New(i18n.T(r.Context(), "请先在本机登录 Tailscale", "Sign in to Tailscale on this computer first"))
		}
		for _, p := range st.Peer {
			osName := "linux"
			switch strings.ToLower(p.OS) {
			case "macos":
				osName = "mac"
			case "linux":
			default:
				continue
			}
			if p.IPv4() == "" {
				continue
			}
			online[p.IPv4()] = p.Online
			list = append(list, config.Device{Name: p.ShortName(), OS: osName, Host: p.IPv4(), Method: "tailscale", Port: 22})
		}
	case "docker":
		list, err = remote.DockerHosts(ctx)
	default:
		writeErr(w, r, 400, "不支持的连接方式", "Unsupported connection method")
		return
	}
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	saved := s.opts.Store.Get().Connections()
	result := make([]deviceView, 0, len(list))
	for _, d := range list {
		d.ID = "candidate-" + source + "-" + d.Alias + "-" + d.Host
		for _, c := range saved {
			if d.SameTarget(c) || source == "tailscale" && d.Host == c.Host {
				d.ID = c.ID
				d.OS = c.OS
				break
			}
		}
		result = append(result, deviceView{Device: d, Online: source != "tailscale" || online[d.Host], Unchecked: source == "ssh"})
	}
	writeJSON(w, 200, map[string][]deviceView{source: result})
}

func (s *Server) connectTailnet(w http.ResponseWriter, r *http.Request) {
	s.startOp(w, r, "settings", "连接 Tailscale", "Connect to Tailscale", 3*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		op.Step(i18n.T(ctx, "读取本机 Tailscale 状态", "Checking Tailscale on this PC"))
		st, err := tailscale.ReadStatus(ctx)
		if err != nil {
			return nil, err
		}
		if st.BackendState != "Running" || st.Self.IPv4() == "" {
			op.Step(i18n.T(ctx, "连接 Tailscale", "Connecting to Tailscale"))
			if err := tailscale.Connect(ctx, s.opts.OpenLogin); err != nil {
				return nil, err
			}
			st, err = tailscale.ReadStatus(ctx)
			if err != nil {
				return nil, err
			}
			if st.BackendState != "Running" || st.Self.IPv4() == "" {
				return nil, errors.New(i18n.T(ctx, "Tailscale 尚未连接，请检查本机客户端", "Tailscale is disconnected. Open Tailscale on this PC and sign in."))
			}
		}
		s.hub.publish("settingsChanged", true)
		return nil, nil
	})
}
