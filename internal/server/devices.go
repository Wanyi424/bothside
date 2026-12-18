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
	"bothside/internal/i18n"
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
		op.Step(i18n.T(ctx, "检查本机目录", "Checking local folders"))
		_, err := remote.ListLocalFolders("", i18n.From(ctx))
		v.Online = err == nil
		return v, err
	}
	if d.Method == "tailscale" {
		op.Step(i18n.T(ctx, "检查 Tailscale 网络和设备状态", "Checking the Tailscale network and device status"))
		st, err := tailscale.ReadStatus(ctx)
		if err != nil {
			return v, err
		}
		if st.BackendState != "Running" {
			return v, errors.New(i18n.T(ctx, "本机 Tailscale 尚未连接", "Tailscale is not connected on this computer"))
		}
		peer, ok := st.FindPeer(d.Host)
		if !ok {
			return v, errors.New(i18n.T(ctx, "在当前 Tailscale 网络中找不到这台设备", "This device was not found in the current Tailscale network"))
		}
		v.TailOnline = &peer.Online
		if !peer.Online {
			return v, errors.New(i18n.T(ctx, "Tailscale 显示此设备已离线", "Tailscale reports that this device is offline"))
		}
	}
	if d.Method == "docker" {
		op.Step(i18n.T(ctx, "检查容器和工作目录", "Checking the container and its working directory"))
	} else {
		op.Step(i18n.T(ctx, "测试 SSH 免密登录和主目录", "Testing passwordless SSH access and checking the home directory"))
	}
	out, err := s.opts.Files.Run(ctx, d, `uname -s && id -un && pwd`)
	if err != nil {
		return v, err
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(out)), "\r", ""), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[len(lines)-1], "/") {
		return v, errors.New(i18n.T(ctx, "无法识别远端的系统或工作目录", "Could not identify the operating system or working directory on the remote device."))
	}
	info := lines[len(lines)-3:]
	if d.Method != "docker" {
		switch info[0] {
		case "Darwin":
			v.OS = "mac"
		case "Linux":
			v.OS = "linux"
		default:
			return v, fmt.Errorf("%s", i18n.F(ctx, "暂不支持远程系统 %s", "Remote system %s is not supported yet", info[0]))
		}
		if d.Alias != "" {
			v.User = info[1]
		}
	}
	v.Home = info[2]
	v.Online = true
	if d.ReverseAlias != "" {
		op.Step(i18n.T(ctx, "检查 Mac 回连 Windows", "Testing SSH from Mac to Windows"))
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
		writeErr(w, r, 404, "找不到这个连接", "This connection could not be found")
		return
	}
	s.startOp(w, r, "check", "测试连接 · "+d.Name, "Test connection · "+d.Name, 45*time.Second, func(ctx context.Context, op *ops.Op) (any, error) {
		v, err := s.probe(ctx, d, op)
		if err != nil {
			v.Error = err.Error()
		}
		s.devices.record(v)
		s.hub.publish("settingsChanged", true)
		if err != nil {
			return nil, err
		}
		op.Step(i18n.T(ctx, "检查 Mutagen 同步服务", "Checking the Mutagen sync service"))
		if s.opts.Sessions == nil {
			return nil, errors.New(i18n.T(ctx, "找不到 Mutagen", "Mutagen could not be found"))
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
		writeErr(w, r, 400, "请检查主机地址和端口", "Check the host address and port")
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
		writeErr(w, r, 400, "请填写 1 到 60 个字的设备名称", "Enter a device name with 1 to 60 characters.")
		return
	}
	title, titleEn := "添加连接", "Add connection"
	if in.ID != "" {
		title, titleEn = "编辑连接", "Edit connection"
	}
	s.startOp(w, r, "settings", title+" · "+in.Name, titleEn+" · "+in.Name, 90*time.Second, func(ctx context.Context, op *ops.Op) (any, error) {
		s.devices.change.Lock()
		defer s.devices.change.Unlock()
		cfg := s.opts.Store.Get()
		for _, c := range cfg.Connections() {
			if c.ID != in.ID && strings.EqualFold(c.Name, in.Name) {
				return nil, errors.New(i18n.T(ctx, "显示名称已存在", "This display name is already in use"))
			}
		}
		if in.ID != "" {
			d, ok := cfg.Device(in.ID)
			if !ok || d.Method == "local" {
				return nil, errors.New(i18n.T(ctx, "找不到要编辑的连接", "Connection not found. Refresh the list and try again."))
			}
			op.SetDeviceID(d.ID)
			op.Step(i18n.T(ctx, "更新显示名称", "Updating the display name"))
			d.Name = in.Name
			err := s.opts.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) {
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
				return nil, fmt.Errorf("%s", i18n.F(ctx, "已存在连接「%s」", "A connection to “%s” already exists", other.Name))
			}
		}
		d.ID = "host-" + strings.ToLower(rand.Text())
		op.SetDeviceID(d.ID)
		if d.Method != "docker" && d.Alias == "" {
			if s.opts.Wizard == nil || s.opts.Wizard.System == nil {
				return nil, errors.New(i18n.T(ctx, "无法访问本机 SSH 配置", "Could not read the SSH configuration on this PC."))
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
		op.Step(i18n.T(ctx, "保存设备连接", "Saving the connection"))
		if err := s.opts.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Devices = append(c.Devices, v.Device) }); err != nil {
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
			return d, errors.New(i18n.T(ctx, "请从运行中的容器中选择", "Choose a running container."))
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
		return d, errors.New(i18n.T(ctx, "容器已停止或不存在", "The container has stopped or no longer exists"))
	case "ssh":
		if in.Alias != "" {
			for _, h := range s.sshHosts() {
				if h.Alias == in.Alias {
					h.Name = in.Name
					return h, nil
				}
			}
			return d, errors.New(i18n.T(ctx, "找不到所选 SSH 配置，请刷新列表", "SSH alias not found. Refresh the list."))
		}
	case "tailscale":
		st, err := tailscale.ReadStatus(ctx)
		if err != nil {
			return d, err
		}
		peer, found := st.FindPeer(in.Host)
		if !found || (peer.OS != "macOS" && peer.OS != "linux" && peer.OS != "Linux") {
			return d, errors.New(i18n.T(ctx, "找不到这台 Tailscale 设备", "This Tailscale device could not be found"))
		}
		d.Alias = ""
	default:
		return d, errors.New(i18n.T(ctx, "请选择连接方式", "Choose a connection method"))
	}
	if !remote.ValidHost(d.Host) || d.Port == 0 || !remote.ValidUser(d.User) {
		return d, errors.New(i18n.T(ctx, "请检查主机、端口和登录用户", "Check the hostname, port, and username."))
	}
	if in.Fingerprint == "" {
		return d, errors.New(i18n.T(ctx, "请先核对主机指纹", "Verify the host fingerprint first"))
	}
	if in.Authorize && in.Password == "" {
		return d, errors.New(i18n.T(ctx, "请输入远程账户的登录密码", "Enter the remote account password."))
	}
	return d, nil
}

func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request) {
	s.devices.change.Lock()
	defer s.devices.change.Unlock()
	id := r.PathValue("id")
	if s.opts.Shares == nil {
		writeErr(w, r, 503, "无法核对同步任务", "Could not check sync sessions.")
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
		writeErr(w, r, 400, "请选择是否启用回连", "Choose whether to allow SSH from Mac to Windows.")
		return
	}
	if s.opts.Wizard == nil || s.opts.Wizard.System == nil {
		writeErr(w, r, 503, "此环境无法配置回连", "Reverse SSH is unavailable on this system.")
		return
	}
	id := r.PathValue("id")
	s.startOp(w, r, "settings", "配置 Mac 回连", "Configure SSH from Mac to Windows", 15*time.Minute, func(ctx context.Context, op *ops.Op) (any, error) {
		s.devices.change.Lock()
		defer s.devices.change.Unlock()
		op.SetDeviceID(id)
		d, ok := s.opts.Store.Get().Device(id)
		if !ok || d.OS != "mac" {
			return nil, errors.New(i18n.T(ctx, "请选择已保存的 Mac", "Choose a saved Mac"))
		}
		if !*req.Enabled {
			op.Step(i18n.T(ctx, "停止回连检测，保留已安装的密钥和系统服务", "Stopping reverse SSH checks. Existing keys and services will stay in place."))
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
