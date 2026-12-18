package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"bothside/internal/config"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/sshconf"
	"bothside/internal/tailscale"
	"bothside/internal/wizard"
)

type deviceView struct {
	config.Device
	TailOnline *bool      `json:"tailOnline,omitempty"`
	Online     bool       `json:"online"`
	Unchecked  bool       `json:"unchecked,omitempty"`
	Reverse    string     `json:"reverse,omitempty"`
	CheckedAt  *time.Time `json:"checkedAt,omitempty"`
	Error      string     `json:"error,omitempty"`
}
type deviceRegistry struct {
	change sync.Mutex
	mu     sync.Mutex
	last   map[string]deviceView
}

func (r *deviceRegistry) record(v deviceView) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		r.last = make(map[string]deviceView)
	}
	r.last[v.ID] = v
}

// 保存的设备和上次主动检测的结果。实时连接状态来自会话推送，
// 设置接口不等待同步服务，也不逐一登录各台机器。
func (s *Server) deviceViews(cfg config.Config) []deviceView {
	s.devices.mu.Lock()
	defer s.devices.mu.Unlock()
	var out []deviceView
	for _, device := range cfg.Connections() {
		v, checked := s.devices.last[device.ID]
		if checked && v.Device.URL("/") != device.URL("/") {
			checked = false
		}
		if !checked {
			v = deviceView{Online: true, Unchecked: true}
		}
		v.Device = device
		if device.ID == config.LocalID {
			if s.opts.Hostname != "" {
				v.Name = s.opts.Hostname
			}
			v.Online = true
			v.Unchecked = false
		}
		if device.ReverseAlias == "" {
			v.Reverse = ""
		} else if v.Reverse == "" {
			v.Reverse = "unknown"
		}
		out = append(out, v)
	}
	return out
}

func (s *Server) routeDevices(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/hosts/catalog", localOnly(s.hostCatalog))
	mux.HandleFunc("POST /api/hosts/fingerprint", localOnly(s.hostFingerprint))
	mux.HandleFunc("POST /api/hosts", localOnly(s.saveDevice))
	mux.HandleFunc("DELETE /api/hosts/{id}", localOnly(s.removeDevice))
	mux.HandleFunc("PUT /api/hosts/{id}/reverse", localOnly(s.reverseDevice))
	mux.HandleFunc("POST /api/hosts/tailscale", localOnly(s.connectTailnet))
}

func (s *Server) settingsChanged() {
	s.InvalidateSessions()
	s.hub.publish("settingsChanged", true)
}

func (s *Server) probe(ctx context.Context, d config.Device, op *ops.Op) (deviceView, error) {
	op.SetDeviceID(d.ID)
	now := time.Now().UTC()
	v := deviceView{Device: d, CheckedAt: &now}
	if d.Method == "local" {
		op.Step("检查本机目录")
		_, err := remote.ListLocalFolders("")
		v.Online = err == nil
		return v, err
	}
	if d.Method == "tailscale" {
		op.Step("检查 Tailscale 网络和设备状态")
		st, err := tailscale.ReadStatus(ctx)
		if err != nil {
			return v, err
		}
		if st.BackendState != "Running" {
			return v, errors.New("本机 Tailscale 尚未连接")
		}
		peer, ok := st.FindPeer(d.Host)
		if !ok {
			return v, errors.New("在当前 Tailscale 网络中找不到这台设备")
		}
		v.TailOnline = &peer.Online
		if !peer.Online {
			return v, errors.New("Tailscale 显示此设备已离线")
		}
	}
	if d.Method == "docker" {
		op.Step("检查容器和工作目录")
	} else {
		op.Step("测试 SSH 免密登录和主目录")
	}
	out, err := s.opts.Files.Run(ctx, d, `uname -s && id -un && pwd`)
	if err != nil {
		return v, err
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(out)), "\r", ""), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[len(lines)-1], "/") {
		return v, errors.New("无法识别远端的系统或工作目录")
	}
	info := lines[len(lines)-3:]
	if d.Method != "docker" {
		switch info[0] {
		case "Darwin":
			v.OS = "mac"
		case "Linux":
			v.OS = "linux"
		default:
			return v, fmt.Errorf("暂不支持远程系统 %s", info[0])
		}
		if d.Alias != "" {
			v.User = info[1]
		}
	}
	v.Home = info[2]
	v.Online = true
	if d.ReverseAlias != "" {
		op.Step("检查 Mac 回连 Windows")
		if err := s.opts.Files.SSH.PingFrom(ctx, d.SSHAddress(), d.ReverseAlias); err != nil {
			v.Reverse = "failed"
			return v, err
		}
		v.Reverse = "ok"
	}
	return v, nil
}

func (s *Server) testDevice(w http.ResponseWriter, r *http.Request, id string) {
	d, ok := s.opts.Store.Get().Device(id)
	if !ok {
		writeError(w, 404, "找不到这个连接")
		return
	}
	s.startOp(w, "check", "测试连接 · "+d.Name, 45*time.Second, func(ctx context.Context, op *ops.Op) (any, error) {
		v, err := s.probe(ctx, d, op)
		if err != nil {
			v.Error = err.Error()
		}
		s.devices.record(v)
		s.hub.publish("settingsChanged", true)
		if err != nil {
			return nil, err
		}
		op.Step("检查 Mutagen 同步服务")
		if s.opts.Sessions == nil {
			return nil, errors.New("找不到 Mutagen")
		}
		if _, err := s.opts.Sessions.List(ctx); err != nil {
			return nil, err
		}
		return v, nil
	})
}

type hostInput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Method      string `json:"method"`
	Host        string `json:"host"`
	Alias       string `json:"alias"`
	OS          string `json:"os"`
	User        string `json:"user"`
	Port        uint16 `json:"port"`
	Fingerprint string `json:"fingerprint"`
	Authorize   bool   `json:"authorize"`
	Password    string `json:"password"`
}

func (s *Server) hostFingerprint(w http.ResponseWriter, r *http.Request) {
	var in hostInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !remote.ValidHost(in.Host) || in.Port == 0 {
		writeError(w, 400, "请检查主机地址和端口")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	print, err := wizard.HostFingerprint(ctx, in.Host, in.Port)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"fingerprint": print})
}

func (s *Server) saveDevice(w http.ResponseWriter, r *http.Request) {
	var in hostInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 60 || strings.ContainsAny(in.Name, "\r\n\x00") {
		writeError(w, 400, "请填写 1 到 60 个字的设备名称")
		return
	}
	title := "添加连接"
	if in.ID != "" {
		title = "编辑连接"
	}
	s.startOp(w, "settings", title+" · "+in.Name, 90*time.Second, func(ctx context.Context, op *ops.Op) (any, error) {
		s.devices.change.Lock()
		defer s.devices.change.Unlock()
		cfg := s.opts.Store.Get()
		for _, c := range cfg.Connections() {
			if c.ID != in.ID && strings.EqualFold(c.Name, in.Name) {
				return nil, errors.New("显示名称已存在")
			}
		}
		if in.ID != "" {
			d, ok := cfg.Device(in.ID)
			if !ok || d.Method == "local" {
				return nil, errors.New("找不到要编辑的连接")
			}
			op.SetDeviceID(d.ID)
			op.Step("更新显示名称")
			d.Name = in.Name
			err := s.opts.Store.Update(func(c *config.Config) {
				if d.ID == config.LegacyMacID {
					c.Mac.DisplayName = in.Name
					return
				}
				for i, v := range c.Devices {
					if v.ID == d.ID {
						c.Devices[i].Name = in.Name
					}
				}
			})
			if err == nil {
				s.settingsChanged()
			}
			return d, err
		}
		d, err := s.connectionInput(ctx, in)
		if err != nil {
			return nil, err
		}
		for _, other := range cfg.Connections() {
			if d.SameTarget(other) {
				return nil, fmt.Errorf("已存在连接「%s」", other.Name)
			}
		}
		d.ID = "host-" + strings.ToLower(rand.Text())
		op.SetDeviceID(d.ID)
		if d.Method != "docker" && d.Alias == "" {
			if s.opts.Wizard == nil || s.opts.Wizard.System == nil {
				return nil, errors.New("无法访问本机 SSH 配置")
			}
			if err := s.opts.Wizard.PrepareHost(ctx, &d, in.Fingerprint, in.Authorize, in.Password); err != nil {
				return nil, err
			}
			in.Password = ""
		}
		v, err := s.probe(ctx, d, op)
		if err != nil {
			return nil, err
		}
		op.Step("保存设备连接")
		if err := s.opts.Store.Update(func(c *config.Config) { c.Devices = append(c.Devices, v.Device) }); err != nil {
			return nil, err
		}
		s.devices.record(v)
		s.settingsChanged()
		return v, nil
	})
}

func (s *Server) connectionInput(ctx context.Context, in hostInput) (config.Device, error) {
	d := config.Device{Name: in.Name, Method: in.Method, Host: in.Host, User: in.User, OS: in.OS, Port: in.Port, Alias: in.Alias}
	switch in.Method {
	case "docker":
		if sshconf.CheckAlias(in.Alias) != nil {
			return d, errors.New("请从运行中的容器中选择")
		}
		running, err := remote.DockerHosts(ctx)
		if err != nil {
			return d, err
		}
		for _, c := range running {
			if c.Alias == in.Alias {
				c.Name = in.Name
				return c, nil
			}
		}
		return d, errors.New("容器已停止或不存在")
	case "ssh":
		if in.Alias != "" {
			for _, h := range s.sshHosts() {
				if h.Alias == in.Alias {
					h.Name = in.Name
					return h, nil
				}
			}
			return d, errors.New("找不到所选 SSH 配置，请刷新列表")
		}
	case "tailscale":
		st, err := tailscale.ReadStatus(ctx)
		if err != nil {
			return d, err
		}
		peer, found := st.FindPeer(in.Host)
		if !found || (peer.OS != "macOS" && peer.OS != "linux" && peer.OS != "Linux") {
			return d, errors.New("找不到这台 Tailscale 设备")
		}
		d.Alias = ""
	default:
		return d, errors.New("请选择连接方式")
	}
	if !remote.ValidHost(d.Host) || d.Port == 0 || !remote.ValidUser(d.User) {
		return d, errors.New("请检查主机、端口和登录用户")
	}
	if in.Fingerprint == "" {
		return d, errors.New("请先核对主机指纹")
	}
	if in.Authorize && in.Password == "" {
		return d, errors.New("请填写一次性登录密码")
	}
	return d, nil
}

func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request) {
	s.devices.change.Lock()
	defer s.devices.change.Unlock()
	id := r.PathValue("id")
	if s.opts.Shares == nil {
		writeError(w, 503, "无法核对同步任务")
		return
	}
	if err := s.opts.Shares.RemoveDevice(r.Context(), id); err != nil {
		writeError(w, 409, err.Error())
		return
	}
	s.devices.mu.Lock()
	delete(s.devices.last, id)
	s.devices.mu.Unlock()
	s.settingsChanged()
	writeOK(w)
}

func (s *Server) reverseDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		writeError(w, 400, "请选择是否启用回连")
		return
	}
	if s.opts.Wizard == nil || s.opts.Wizard.System == nil {
		writeError(w, 503, "此环境无法配置回连")
		return
	}
	id := r.PathValue("id")
	s.startOp(w, "settings", "配置 Mac 回连", 15*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		s.devices.change.Lock()
		defer s.devices.change.Unlock()
		op.SetDeviceID(id)
		d, ok := s.opts.Store.Get().Device(id)
		if !ok || d.OS != "mac" {
			return nil, errors.New("请选择已保存的 Mac")
		}
		if !*req.Enabled {
			op.Step("停止回连检测，保留已安装的密钥和系统服务")
		}
		if err := s.opts.Wizard.SetReverse(ctx, d, *req.Enabled); err != nil {
			return nil, err
		}
		defer s.settingsChanged()
		if *req.Enabled {
			d, _ = s.opts.Store.Get().Device(id)
			v, err := s.probe(ctx, d, op)
			s.devices.record(v)
			return v, err
		}
		return nil, nil
	})
}
