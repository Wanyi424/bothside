// Package config 负责读写 bothside 的配置文件（YAML）。
//
// 配置文件是 bothside 管理内容的唯一依据，格式见 docs/design.md 第 15 节。
// 运行状态（是否暂停、同步状态、冲突等）不写进配置文件，随时向 Mutagen 查询。
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"go.yaml.in/yaml/v3"
)

const (
	// CurrentVersion 是当前配置文件格式的版本号。
	CurrentVersion = 2
	// DefaultPort 是控制面板默认使用的端口。
	DefaultPort = 27820
)

// Config 是配置文件的完整内容。
type Config struct {
	Version     int      `yaml:"version"`
	Panel       Panel    `yaml:"panel"`
	Autostart   bool     `yaml:"autostart"`
	Mac         Mac      `yaml:"mac"`
	Windows     Windows  `yaml:"windows"`
	Devices     []Device `yaml:"devices,omitempty"`
	StopOnExit  bool     `yaml:"stop_on_exit,omitempty"`
	WaitForSync bool     `yaml:"wait_for_sync,omitempty"`
	Shares      []Share  `yaml:"shares"`
}

// Panel 是控制面板的设置。
type Panel struct {
	RemoteDisabled bool `yaml:"remote_disabled,omitempty"`
	Port           int  `yaml:"port"`
	// PasswordHash 只保存密码的加密指纹（bcrypt），不保存明文。为空表示还没设置密码。
	PasswordHash string `yaml:"password_hash,omitempty"`
}

// Mac 是要连接的那台 Mac 的信息。
type Mac struct {
	DisplayName     string `yaml:"display_name,omitempty" json:"display_name,omitempty"`
	ReverseDisabled bool   `yaml:"reverse_disabled,omitempty" json:"-"`
	TailscaleName   string `yaml:"tailscale_name,omitempty" json:"tailscale_name,omitempty"`
	TailscaleIP     string `yaml:"tailscale_ip,omitempty" json:"tailscale_ip,omitempty"`
	User            string `yaml:"user,omitempty" json:"user,omitempty"`
	// SSHAlias 是 Windows 上连接 Mac 用的 SSH 别名。
	SSHAlias string `yaml:"ssh_alias,omitempty" json:"ssh_alias,omitempty"`
	// HostKeyFingerprint 是向导首次连接时记录的 Mac 主机密钥指纹，显示在设置页供核对。
	HostKeyFingerprint string `yaml:"host_key_fingerprint,omitempty" json:"host_key_fingerprint,omitempty"`
}

// Windows 是本机（主控机）的信息。
type Windows struct {
	TailscaleIP string `yaml:"tailscale_ip,omitempty" json:"tailscale_ip,omitempty"`
	// User 是 Mac 登录这台 Windows 时使用的账户名。
	User string `yaml:"user,omitempty" json:"user,omitempty"`
	// MacSideAlias 是 Mac 上登录这台 Windows 用的 SSH 别名。
	MacSideAlias string `yaml:"mac_side_alias,omitempty" json:"mac_side_alias,omitempty"`
	// MacSideKey 是 Mac 上用来登录这台 Windows 的私钥路径。
	MacSideKey string `yaml:"mac_side_key,omitempty" json:"mac_side_key,omitempty"`
}

// Share 是一个由 bothside 管理的共享目录。
type Share struct {
	Name  string   `yaml:"name"`
	Alpha Location `yaml:"alpha,omitempty"`
	Beta  Location `yaml:"beta,omitempty"`
	// 保留旧文件和旧版面板写入的 Windows 与 Mac 路径。
	WindowsPath string `yaml:"windows_path,omitempty"`
	MacPath     string `yaml:"mac_path,omitempty"`
	// 未指定同步模式时沿用 Mutagen 的安全双向模式。
	Mode      string   `yaml:"mode,omitempty"`
	IgnoreVCS bool     `yaml:"ignore_vcs"`
	Ignores   []string `yaml:"ignores"`
}

// SyncMode 返回共享目录的同步模式。
func (s Share) SyncMode() string {
	if s.Mode == "" {
		return "two-way-safe"
	}
	return s.Mode
}

// SetupDone 表示新手向导是否已完成：两个方向的 SSH 都已配置好。
func (c Config) SetupDone() bool {
	return c.Mac.SSHAlias != "" && c.Windows.MacSideAlias != ""
}

// FindShare 按名称查找由 bothside 管理的共享目录。
func (c Config) FindShare(name string) (Share, bool) {
	for _, s := range c.Shares {
		if s.Name == name {
			return s, true
		}
	}
	return Share{}, false
}

// PutShare 添加或替换同名的共享目录。
func (c *Config) PutShare(share Share) {
	for i, s := range c.Shares {
		if s.Name == share.Name {
			c.Shares[i] = share
			return
		}
	}
	c.Shares = append(c.Shares, share)
}

// RemoveShare 按名称删除共享目录，不存在时什么都不做。
func (c *Config) RemoveShare(name string) {
	c.Shares = slices.DeleteFunc(c.Shares, func(s Share) bool { return s.Name == name })
}

// Default 返回第一次使用时的配置。
func Default() Config {
	return Config{
		Version: CurrentVersion,
		Panel:   Panel{Port: DefaultPort},
		Shares:  []Share{},
	}
}

func (c Config) validate() error {
	if c.Version > CurrentVersion {
		return fmt.Errorf("配置文件来自更新版本的 bothside（格式版本 %d），请升级 bothside", c.Version)
	}
	if c.Panel.Port < 1 || c.Panel.Port > 65535 {
		return fmt.Errorf("控制面板端口 %d 无效，应在 1～65535 之间", c.Panel.Port)
	}
	return nil
}

// Store 在内存中保存当前配置，并负责写回文件。可以在多个 goroutine 中同时使用。
type Store struct {
	path string
	mu   sync.Mutex
	cfg  Config
}

// Open 读取配置文件。文件不存在时返回默认配置，firstRun 为 true；
// 此时不会立即创建文件，第一次修改设置时才写入。
func Open(path string) (store *Store, firstRun bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Store{path: path, cfg: Default()}, true, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取配置文件失败：%w", err)
	}

	// 先填好默认值，文件里没写的项就保持默认。
	cfg := Default()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, false, fmt.Errorf("配置文件格式错误（%s）：%w", path, err)
	}
	if err := cfg.validate(); err != nil {
		return nil, false, fmt.Errorf("配置文件有误（%s）：%w", path, err)
	}
	return &Store{path: path, cfg: cfg}, false, nil
}

// Path 返回配置文件的位置。
func (s *Store) Path() string { return s.path }

// Get 返回当前配置。返回值只用于读取，修改请用 Update。
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Update 修改配置并写回文件。fn 修改的是一份副本，只有写入成功后才会生效。
func (s *Store) Update(fn func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.cfg
	next.Version = CurrentVersion
	next.Devices = slices.Clone(next.Devices)
	next.Shares = append([]Share(nil), s.cfg.Shares...)
	fn(&next)
	if err := next.validate(); err != nil {
		return err
	}
	if s.cfg.Version < CurrentVersion {
		// 旧程序不能读取新格式。首次保存前保留一份原始配置，不覆盖已有备份。
		if err := backupV1(s.path); err != nil {
			return fmt.Errorf("备份旧版配置失败：%w", err)
		}
	}
	if err := write(s.path, next); err != nil {
		return err
	}
	s.cfg = next
	return nil
}

func backupV1(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path+".v1.bak", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// write 先写到临时文件再改名替换，避免写到一半出错时把原文件弄坏。
func write(path string, cfg Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("生成配置文件内容失败：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("创建配置文件夹失败：%w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入配置文件失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("保存配置文件失败：%w", err)
	}
	return nil
}
