package config

import (
	"fmt"
	"strings"
)

const (
	LocalID     = "local"
	LegacyMacID = "mac"
)

// Device 是保存的连接，不持久化探测状态或一次性密码。SSH 别名、设备 ID 和显示名称相互独立。
type Device struct {
	ID           string `yaml:"id" json:"id"`
	Name         string `yaml:"name" json:"name"`
	OS           string `yaml:"os" json:"os"`
	Method       string `yaml:"method" json:"method"`
	Host         string `yaml:"host" json:"host"`
	Alias        string `yaml:"alias,omitempty" json:"alias"`
	User         string `yaml:"user,omitempty" json:"user"`
	Port         uint16 `yaml:"port,omitempty" json:"port"`
	Home         string `yaml:"home,omitempty" json:"home,omitempty"`
	Fingerprint  string `yaml:"fingerprint,omitempty" json:"fingerprint,omitempty"`
	ReverseAlias string `yaml:"reverse_alias,omitempty" json:"reverseAlias,omitempty"`
	ReverseKey   string `yaml:"reverse_key,omitempty" json:"-"`
}

type Location struct {
	DeviceID string `yaml:"device" json:"deviceId"`
	Path     string `yaml:"path" json:"path"`
}

func (s Share) Locations() (Location, Location) {
	if s.Alpha.DeviceID == "" && s.Beta.DeviceID == "" {
		return Location{LocalID, s.WindowsPath}, Location{LegacyMacID, s.MacPath}
	}
	return s.Alpha, s.Beta
}

func (c Config) Device(id string) (Device, bool) {
	switch id {
	case LocalID:
		return Device{ID: id, Name: "Windows", OS: "windows", Method: "local", Host: "localhost"}, true
	case LegacyMacID:
		m := c.Mac
		if m.SSHAlias == "" {
			return Device{}, false
		}
		name := m.DisplayName
		if name == "" {
			name = m.TailscaleName
		}
		if name == "" {
			name = "Mac"
		}
		d := Device{ID: id, Name: name, OS: "mac", Method: "ssh", Host: m.SSHAlias, Alias: m.SSHAlias, User: m.User, Port: 22, Fingerprint: m.HostKeyFingerprint}
		if m.TailscaleIP != "" {
			d.Method = "tailscale"
			d.Host = m.TailscaleIP
		}
		if !m.ReverseDisabled {
			d.ReverseAlias = c.Windows.MacSideAlias
			d.ReverseKey = c.Windows.MacSideKey
		}
		return d, true
	}
	for _, d := range c.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

func (c Config) Connections() []Device {
	local, _ := c.Device(LocalID)
	list := []Device{local}
	if mac, ok := c.Device(LegacyMacID); ok {
		list = append(list, mac)
	}
	return append(list, c.Devices...)
}

// SSHAddress 用在 OpenSSH；Mutagen 对有端口的 SSH 地址使用不同的语法。
func (d Device) SSHAddress() string {
	if d.Alias != "" {
		return d.Alias
	}
	if d.Port != 0 && d.Port != 22 {
		return fmt.Sprintf("ssh://%s@%s:%d", d.User, d.Host, d.Port)
	}
	return d.User + "@" + d.Host
}

func (d Device) URL(path string) string {
	switch d.Method {
	case "local":
		return path
	case "docker":
		user := ""
		if d.User != "" {
			user = d.User + "@"
		}
		return "docker://" + user + d.Alias + path
	default:
		if d.Alias != "" {
			return d.Alias + ":" + path
		}
		addr := d.User + "@" + d.Host
		if d.Port != 0 && d.Port != 22 {
			addr += fmt.Sprintf(":%d", d.Port)
		}
		return addr + ":" + path
	}
}

func (d Device) SameTarget(other Device) bool {
	if d.ID != "" && d.ID == other.ID {
		return true
	}
	if d.Method == "local" || other.Method == "local" {
		return d.Method == other.Method
	}
	if d.Method == "docker" || other.Method == "docker" {
		return d.Method == other.Method && d.Alias == other.Alias
	}
	if d.Alias != "" && strings.EqualFold(d.Alias, other.Alias) {
		return true
	}
	return d.Host != "" && strings.EqualFold(d.Host, other.Host) && d.Port == other.Port && d.User == other.User
}
