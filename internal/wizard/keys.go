package wizard

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"bothside/internal/config"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/sshconf"
	"bothside/internal/tailscale"
)

const (
	defaultMacAlias = "bothside-mac"
	defaultWinAlias = "bothside-win"
	macKeyName      = "bothside_mac_ed25519" // Windows 上用来登录 Mac 的密钥
	winKeyName      = "bothside_win_ed25519" // Mac 上用来登录 Windows 的密钥
)

// ---- 第 5 步：Windows → Mac 免密登录 ----

func (w *Wizard) checkWinToMac(ctx context.Context) StepState {
	cfg := w.Store.Get()
	switch {
	case cfg.Mac.TailscaleIP == "" || cfg.Mac.User == "":
		return blocked("请先完成「选择 Mac」")
	case w.SSH == nil:
		return StepState{Status: StatusError, Text: "找不到 ssh 程序", Detail: "请在 Windows 设置的\"可选功能\"里安装\"OpenSSH 客户端\"。"}
	}

	if cfg.Mac.SSHAlias != "" {
		if err := w.SSH.Ping(ctx, cfg.Mac.SSHAlias); err != nil {
			return failed(fmt.Sprintf("别名 %s 无法免密登录 Mac", cfg.Mac.SSHAlias), err)
		}
		w.recordFingerprint(ctx, cfg)
		return done(fmt.Sprintf("可以免密登录 Mac（SSH 别名 %s）", cfg.Mac.SSHAlias), nil)
	}

	// 沿用 Windows 上已有的、指向这台 Mac 的别名。
	if h, ok := w.existingMacAlias(ctx, cfg); ok {
		if err := w.SSH.Ping(ctx, h.Alias); err == nil {
			if err := w.Store.Update(func(c *config.Config) { c.Mac.SSHAlias = h.Alias }); err != nil {
				return failed("保存配置失败", err)
			}
			w.recordFingerprint(ctx, w.Store.Get())
			return done(fmt.Sprintf("检测到已有的配置，沿用 SSH 别名 %s", h.Alias), nil)
		}
	}
	hosts := w.windowsSSHHosts()
	return todo("需要配置 Windows 免密登录 Mac",
		"bothside 会在这台 Windows 上生成一把专用密钥，用你输入的 Mac 登录密码登录一次，把密钥放到 Mac 上。密码只用这一次，不会保存。",
		map[string]any{"defaultAlias": defaultMacAlias, "defaultAliasTaken": sshconf.HasAlias(hosts, defaultMacAlias)})
}

func (w *Wizard) runWinToMac(ctx context.Context, input json.RawMessage) error {
	var in struct {
		Password string `json:"password"`
		Alias    string `json:"alias"`
	}
	if err := decode(input, &in); err != nil {
		return err
	}
	if in.Password == "" {
		return inputErr("请输入 Mac 的登录密码")
	}
	if in.Alias == "" {
		in.Alias = defaultMacAlias
	}
	if err := sshconf.CheckAlias(in.Alias); err != nil {
		return &InputError{Message: err.Error()}
	}
	cfg := w.Store.Get()
	if cfg.Mac.TailscaleIP == "" || cfg.Mac.User == "" {
		return inputErr("请先完成「选择 Mac」")
	}
	user, err := w.System.User()
	if err != nil {
		return err
	}
	sshDir := filepath.Join(user.Home, ".ssh")
	hosts := w.windowsSSHHosts()
	if sshconf.HasAlias(hosts, in.Alias) {
		if h, _ := findAlias(hosts, in.Alias); h.Target() != cfg.Mac.TailscaleIP {
			return inputErr("Windows 的 SSH 配置里已经有名为 %s 的别名，指向别的地址。请换一个别名", in.Alias)
		}
	}

	log := ops.From(ctx)

	// 1. 准备密钥：已有就沿用，没有才生成。
	log.Step("准备 Windows 上的专用密钥")
	pub, err := ensureWindowsKey(ctx, sshDir, w.System, user.SID)
	if err != nil {
		return err
	}

	// 2. 用密码登录 Mac 一次，把公钥加进 Mac 的授权文件。
	log.Step("用密码登录 Mac，把公钥加进 Mac 的授权文件")
	hostKey, err := installKeyWithPassword(ctx, cfg.Mac.TailscaleIP, cfg.Mac.User, in.Password, pub)
	if err != nil {
		return err
	}

	// 3. 记录 Mac 的主机身份。Tailscale 已经确认了设备身份，所以直接信任（见 docs/design.md 第 18 节）。
	log.Step("记录 Mac 的主机身份")
	knownHosts := filepath.Join(sshDir, "known_hosts")
	log.Log(ops.KindInfo, "Mac 的主机指纹："+ssh.FingerprintSHA256(hostKey)+"，记录到 "+knownHosts)
	if err := trustHost(knownHosts, cfg.Mac.TailscaleIP, hostKey); err != nil {
		return err
	}

	// 4. 在 Windows 的 SSH 配置末尾追加别名。
	log.Step("在 Windows 的 SSH 配置末尾追加别名 " + in.Alias)
	if sshconf.HasAlias(hosts, in.Alias) {
		log.Log(ops.KindInfo, "已经有这个别名并且指向这台 Mac，不再追加")
	} else {
		block := sshconf.Block("Windows → Mac", in.Alias,
			sshconf.Option{Key: "HostName", Value: cfg.Mac.TailscaleIP},
			sshconf.Option{Key: "User", Value: cfg.Mac.User},
			sshconf.Option{Key: "IdentityFile", Value: "~/.ssh/" + macKeyName},
			sshconf.Option{Key: "IdentitiesOnly", Value: "yes"},
			sshconf.Option{Key: "BatchMode", Value: "yes"},
		)
		log.Log(ops.KindInfo, "追加到 "+filepath.Join(sshDir, "config")+"：")
		log.Log(ops.KindInput, block)
		if err := appendFile(filepath.Join(sshDir, "config"), block); err != nil {
			return fmt.Errorf("写入 Windows 的 SSH 配置失败：%w", err)
		}
	}

	// 5. 用 Windows 自带的 ssh 测试一次。
	log.Step("测试免密登录")
	if err := w.SSH.Ping(ctx, in.Alias); err != nil {
		return fmt.Errorf("配置完成，但测试登录失败：%w", err)
	}
	return w.Store.Update(func(c *config.Config) {
		c.Mac.SSHAlias = in.Alias
		c.Mac.HostKeyFingerprint = ssh.FingerprintSHA256(hostKey)
	})
}

// ensureWindowsKey 返回 Windows 上 bothside 专用密钥的公钥；密钥不存在时生成一把。
func ensureWindowsKey(ctx context.Context, sshDir string, sys interface{ RestrictToUser(file, sid string) error }, sid string) (string, error) {
	priv := filepath.Join(sshDir, macKeyName)
	if data, err := os.ReadFile(priv + ".pub"); err == nil {
		if _, statErr := os.Stat(priv); statErr == nil {
			ops.Info(ctx, "沿用已有的密钥 "+priv)
			return strings.TrimSpace(string(data)), nil
		}
	}
	if _, err := os.Stat(priv); err == nil {
		return "", fmt.Errorf("%s 已经存在，但缺少对应的 .pub 公钥文件。为避免覆盖，请把它移走后重试", priv)
	}
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return "", err
	}
	privPEM, pub, err := generateKey("bothside-windows-to-mac")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(priv, privPEM, 0o600); err != nil {
		return "", fmt.Errorf("保存密钥失败：%w", err)
	}
	if err := sys.RestrictToUser(priv, sid); err != nil {
		return "", err
	}
	if err := os.WriteFile(priv+".pub", []byte(pub+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("保存公钥失败：%w", err)
	}
	ops.Info(ctx, "已生成新的 ED25519 密钥 "+priv+"（私钥只有你的账户能读取）")
	return pub, nil
}

// generateKey 生成一把 ED25519 密钥，返回 OpenSSH 格式的私钥和一行公钥。
func generateKey(comment string) (privPEM []byte, pub string, err error) {
	pk, sk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	block, err := ssh.MarshalPrivateKey(sk, comment)
	if err != nil {
		return nil, "", err
	}
	sshPub, err := ssh.NewPublicKey(pk)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " " + comment, nil
}

const authorizeScript = `mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh" && touch "$HOME/.ssh/authorized_keys" && chmod 600 "$HOME/.ssh/authorized_keys" || exit 3
grep -qxF "$1" "$HOME/.ssh/authorized_keys" || printf '%s\n' "$1" >> "$HOME/.ssh/authorized_keys"`

// installKeyWithPassword 用密码登录 Mac，把公钥加进授权文件，返回 Mac 的主机密钥。
func installKeyWithPassword(ctx context.Context, ip, user, password, pub string) (ssh.PublicKey, error) {
	log := ops.From(ctx)
	log.Log(ops.KindCommand, fmt.Sprintf("（bothside 内置 SSH）以 %s 身份登录 %s:22，使用你输入的密码（不会显示，也不会保存）", user, ip))
	var hostKey ssh.PublicKey
	answer := func(_, _ string, questions []string, _ []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range answers {
			answers[i] = password
		}
		return answers, nil
	}
	cfg := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{ssh.Password(password), ssh.KeyboardInteractive(answer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			hostKey = key
			return nil
		},
		Timeout: 10 * time.Second,
	}
	client, err := dialSSH(ctx, net.JoinHostPort(ip, "22"), cfg)
	if err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, inputErr("登录 Mac 失败：用户名或密码不正确（原始信息：%v）", err)
		}
		return nil, fmt.Errorf("连接 Mac 失败：%w", err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	log.Log(ops.KindStdout, "登录成功")
	log.Log(ops.KindCommand, "在 Mac 上执行（$1 是公钥 "+pub+"）：")
	log.Log(ops.KindInput, authorizeScript)
	if out, err := sess.CombinedOutput(remote.RemoteCommand(authorizeScript, pub)); err != nil {
		return nil, fmt.Errorf("把密钥放到 Mac 上失败：%v：%s", err, strings.TrimSpace(string(out)))
	}
	log.Log(ops.KindStdout, "公钥已在 Mac 的 ~/.ssh/authorized_keys 里")
	return hostKey, nil
}

func dialSSH(ctx context.Context, addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	d := net.Dialer{Timeout: cfg.Timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// fetchHostKey 只做握手、不登录，取得对方的 ED25519 主机密钥。
func fetchHostKey(ctx context.Context, addr string) (ssh.PublicKey, error) {
	ops.From(ctx).Log(ops.KindCommand, "（bothside 内置 SSH）与 "+addr+" 握手，读取 ED25519 主机密钥（不登录）")
	var key ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User:              "bothside",
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			key = k
			return nil
		},
		Timeout: 8 * time.Second,
	}
	client, err := dialSSH(ctx, addr, cfg)
	if client != nil {
		client.Close()
	}
	if key == nil {
		if err == nil {
			err = errors.New("没有拿到主机密钥")
		}
		return nil, fmt.Errorf("无法读取 %s 的主机密钥：%w", addr, err)
	}
	ops.From(ctx).Log(ops.KindStdout, "主机指纹："+ssh.FingerprintSHA256(key))
	return key, nil
}

// trustHost 把主机密钥记进 known_hosts。已经记录过同样的密钥就跳过；记录的密钥不一样就报错，不覆盖。
func trustHost(file, host string, key ssh.PublicKey) error {
	if _, err := os.Stat(file); err == nil {
		cb, err := knownhosts.New(file)
		if err == nil {
			err = cb(net.JoinHostPort(host, "22"), &net.TCPAddr{IP: net.ParseIP(host), Port: 22}, key)
			var keyErr *knownhosts.KeyError
			switch {
			case err == nil:
				return nil
			case errors.As(err, &keyErr) && len(keyErr.Want) > 0:
				return fmt.Errorf("Windows 上记录的 %s 的主机身份和现在的不一致。如果 Mac 重装过系统，"+
					"请先从 %s 里删除 %s 的旧记录，再重试", host, file, host)
			}
		}
	}
	return appendFile(file, knownhosts.Line([]string{host}, key)+"\n")
}

func (w *Wizard) recordFingerprint(ctx context.Context, cfg config.Config) {
	if cfg.Mac.HostKeyFingerprint != "" || cfg.Mac.TailscaleIP == "" {
		return
	}
	if key, err := fetchHostKey(ctx, net.JoinHostPort(cfg.Mac.TailscaleIP, "22")); err == nil {
		_ = w.Store.Update(func(c *config.Config) { c.Mac.HostKeyFingerprint = ssh.FingerprintSHA256(key) })
	}
}

// ---- 第 6 步：Mac 端的密钥 ----

const probeKeysScript = `cd "$HOME/.ssh" 2>/dev/null || exit 0
for pub in *.pub; do
  key="${pub%.pub}"
  [ -f "$key" ] || continue
  if ssh -n -o BatchMode=yes -o IdentitiesOnly=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -i "$HOME/.ssh/$key" "$1@$2" echo ok 2>/dev/null | grep -q ok; then
    echo "$HOME/.ssh/$key"
    exit 0
  fi
done
exit 0`

const genMacKeyScript = `mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh" || exit 3
k="$HOME/.ssh/` + winKeyName + `"
[ -f "$k" ] || ssh-keygen -q -t ed25519 -N '' -C bothside-mac-to-windows -f "$k" || exit 4
echo "$k"`

func (w *Wizard) checkMacKey(ctx context.Context) StepState {
	cfg := w.Store.Get()
	switch {
	case cfg.Mac.SSHAlias == "":
		return blocked("请先完成「Windows 登录 Mac」")
	case cfg.Windows.TailscaleIP == "" || cfg.Windows.User == "":
		return blocked("请先完成「连接 Tailscale」")
	}
	if cfg.Windows.MacSideKey != "" {
		if _, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, `test -f "$1" && test -f "$1.pub"`, cfg.Windows.MacSideKey); err == nil {
			return done("将使用 Mac 上的密钥 "+cfg.Windows.MacSideKey, nil)
		}
	}
	// 沿用 Mac 上已有的：先看 SSH 配置里指向这台 Windows 的别名，再试 ~/.ssh 里已有的密钥能否登录。
	key := ""
	if h, ok := w.existingWinAlias(ctx, cfg); ok && h.IdentityFile != "" {
		key = w.macAbsPath(ctx, cfg, h.IdentityFile)
	}
	if key == "" {
		out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, probeKeysScript, cfg.Windows.User, cfg.Windows.TailscaleIP)
		if err != nil {
			return failed("无法在 Mac 上检查已有的密钥", err)
		}
		key = strings.TrimSpace(string(out))
	}
	if key != "" {
		if err := w.Store.Update(func(c *config.Config) { c.Windows.MacSideKey = key }); err != nil {
			return failed("保存配置失败", err)
		}
		return done("检测到 Mac 上已有可以使用的密钥："+key, nil)
	}
	return todo("需要在 Mac 上生成一把登录 Windows 用的密钥",
		"bothside 会通过刚打通的 Windows → Mac 连接，在 Mac 上生成 ~/.ssh/"+winKeyName+"。已有同名密钥时直接沿用。", nil)
}

func (w *Wizard) runMacKey(ctx context.Context) error {
	cfg := w.Store.Get()
	if cfg.Mac.SSHAlias == "" {
		return inputErr("请先完成「Windows 登录 Mac」")
	}
	ops.From(ctx).Step("在 Mac 上生成密钥（已有同名密钥时沿用）")
	out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, genMacKeyScript)
	if err != nil {
		return fmt.Errorf("在 Mac 上生成密钥失败：%w", err)
	}
	key := strings.TrimSpace(string(out))
	return w.Store.Update(func(c *config.Config) { c.Windows.MacSideKey = key })
}

// ---- 第 8 步：Mac → Windows 免密登录 ----

const macKnownHostsScript = `mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh" || exit 3
kh="$HOME/.ssh/known_hosts"
touch "$kh"
if ssh-keygen -F "$1" -f "$kh" >/dev/null 2>&1; then echo known; else printf '%s %s\n' "$1" "$2" >> "$kh" && echo added; fi`

// macAppendConfigScript 生成在 Mac 的 SSH 配置末尾追加 block 的脚本。block 直接写在脚本里（here document），
// 不作为命令行参数传递。
func macAppendConfigScript(block string) string {
	return `mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh" || exit 3
cat >> "$HOME/.ssh/config" <<'BOTHSIDE_EOF'
` + block + `
BOTHSIDE_EOF
chmod 600 "$HOME/.ssh/config"`
}

func (w *Wizard) checkMacToWin(ctx context.Context) StepState {
	cfg := w.Store.Get()
	switch {
	case cfg.Mac.SSHAlias == "":
		return blocked("请先完成「Windows 登录 Mac」")
	case cfg.Windows.MacSideKey == "":
		return blocked("请先完成「Mac 端的密钥」")
	}
	if cfg.Windows.MacSideAlias != "" {
		if err := w.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, cfg.Windows.MacSideAlias); err != nil {
			return failed(fmt.Sprintf("Mac 上的别名 %s 无法免密登录 Windows", cfg.Windows.MacSideAlias), err)
		}
		return done(fmt.Sprintf("Mac 可以免密登录 Windows：在 Mac 终端输入 ssh %s", cfg.Windows.MacSideAlias), nil)
	}
	if h, ok := w.existingWinAlias(ctx, cfg); ok {
		if err := w.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, h.Alias); err == nil {
			if err := w.Store.Update(func(c *config.Config) { c.Windows.MacSideAlias = h.Alias }); err != nil {
				return failed("保存配置失败", err)
			}
			return done(fmt.Sprintf("检测到 Mac 上已有的别名，沿用：在 Mac 终端输入 ssh %s", h.Alias), nil)
		}
	}
	hosts, _ := w.macSSHHosts(ctx, cfg)
	return todo("需要在 Mac 上配置登录 Windows 的别名",
		"bothside 会在 Mac 的 SSH 配置末尾追加一个别名，并记录这台 Windows 的主机身份。之后在 Mac 终端输入 ssh 加别名就能登录。",
		map[string]any{"defaultAlias": defaultWinAlias, "defaultAliasTaken": sshconf.HasAlias(hosts, defaultWinAlias)})
}

func (w *Wizard) runMacToWin(ctx context.Context, input json.RawMessage) error {
	var in struct {
		Alias string `json:"alias"`
	}
	if err := decode(input, &in); err != nil {
		return err
	}
	if in.Alias == "" {
		in.Alias = defaultWinAlias
	}
	if err := sshconf.CheckAlias(in.Alias); err != nil {
		return &InputError{Message: err.Error()}
	}
	cfg := w.Store.Get()
	if cfg.Mac.SSHAlias == "" || cfg.Windows.MacSideKey == "" || cfg.Windows.TailscaleIP == "" {
		return inputErr("请先完成前面的步骤")
	}
	log := ops.From(ctx)
	log.Step("读取 Mac 的 SSH 配置")
	hosts, err := w.macSSHHosts(ctx, cfg)
	if err != nil {
		return fmt.Errorf("读取 Mac 的 SSH 配置失败：%w", err)
	}
	if h, ok := findAlias(hosts, in.Alias); ok && h.Target() != cfg.Windows.TailscaleIP {
		return inputErr("Mac 的 SSH 配置里已经有名为 %s 的别名，指向别的地址。请换一个别名", in.Alias)
	}

	// 1. 在 Mac 上记录这台 Windows 的主机身份（通过本机握手读取，不需要管理员权限）。
	log.Step("读取这台 Windows 的主机身份")
	key, err := fetchHostKey(ctx, "127.0.0.1:22")
	if err != nil {
		return fmt.Errorf("%w。请先完成「Windows 的 SSH 服务和防火墙」，确认 Windows 的 SSH 服务正在运行", err)
	}
	keyLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	log.Step("在 Mac 的 known_hosts 里记录这台 Windows")
	if _, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, macKnownHostsScript, cfg.Windows.TailscaleIP, keyLine); err != nil {
		return fmt.Errorf("在 Mac 上记录 Windows 的主机身份失败：%w", err)
	}

	// 2. 在 Mac 的 SSH 配置末尾追加别名。
	log.Step("在 Mac 的 SSH 配置末尾追加别名 " + in.Alias)
	if sshconf.HasAlias(hosts, in.Alias) {
		log.Log(ops.KindInfo, "已经有这个别名并且指向这台 Windows，不再追加")
	} else {
		block := sshconf.Block("Mac → Windows", in.Alias,
			sshconf.Option{Key: "HostName", Value: cfg.Windows.TailscaleIP},
			sshconf.Option{Key: "User", Value: cfg.Windows.User},
			sshconf.Option{Key: "IdentityFile", Value: cfg.Windows.MacSideKey},
			sshconf.Option{Key: "IdentitiesOnly", Value: "yes"},
		)
		if _, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, macAppendConfigScript(block)); err != nil {
			return fmt.Errorf("写入 Mac 的 SSH 配置失败：%w", err)
		}
	}

	// 3. 测试反向登录。
	log.Step("测试从 Mac 登录 Windows")
	if err := w.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, in.Alias); err != nil {
		return fmt.Errorf("配置完成，但测试登录失败：%w", err)
	}
	return w.Store.Update(func(c *config.Config) { c.Windows.MacSideAlias = in.Alias })
}

// ---- 读取两边的 SSH 配置 ----

func (w *Wizard) windowsSSHHosts() []sshconf.Host {
	user, err := w.System.User()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(user.Home, ".ssh", "config"))
	if err != nil {
		return nil
	}
	return sshconf.Parse(string(data))
}

func (w *Wizard) macSSHHosts(ctx context.Context, cfg config.Config) ([]sshconf.Host, error) {
	out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, `cat "$HOME/.ssh/config" 2>/dev/null; exit 0`)
	if err != nil {
		return nil, err
	}
	return sshconf.Parse(string(out)), nil
}

// existingMacAlias 在 Windows 的 SSH 配置里找指向这台 Mac 的别名（作者原来的 mac-dev 就会在这里被找到）。
func (w *Wizard) existingMacAlias(ctx context.Context, cfg config.Config) (sshconf.Host, bool) {
	hosts := w.windowsSSHHosts()
	st, err := w.Tailscale(ctx)
	if err == nil {
		if p, ok := st.FindPeer(cfg.Mac.TailscaleIP); ok {
			return findHost(hosts, p)
		}
	}
	return sshconf.FindByAddress(hosts, cfg.Mac.TailscaleIP, cfg.Mac.TailscaleName)
}

// existingWinAlias 在 Mac 的 SSH 配置里找指向这台 Windows 的别名。
func (w *Wizard) existingWinAlias(ctx context.Context, cfg config.Config) (sshconf.Host, bool) {
	hosts, err := w.macSSHHosts(ctx, cfg)
	if err != nil {
		return sshconf.Host{}, false
	}
	addrs := []string{cfg.Windows.TailscaleIP}
	if st, err := w.Tailscale(ctx); err == nil {
		addrs = append(addrs, st.Self.DNSName, st.Self.ShortName(), st.Self.HostName)
	}
	return sshconf.FindByAddress(hosts, addrs...)
}

func findHost(hosts []sshconf.Host, p tailscale.Peer) (sshconf.Host, bool) {
	return sshconf.FindByAddress(hosts, p.IPv4(), p.DNSName, p.ShortName(), p.HostName)
}

func findAlias(hosts []sshconf.Host, alias string) (sshconf.Host, bool) {
	for _, h := range hosts {
		if strings.EqualFold(h.Alias, alias) {
			return h, true
		}
	}
	return sshconf.Host{}, false
}

// macAbsPath 把 Mac 配置里以 ~/ 开头的路径换成完整路径（SSH 配置文件和检查命令都需要完整路径）。
func (w *Wizard) macAbsPath(ctx context.Context, cfg config.Config, p string) string {
	if !strings.HasPrefix(p, "~/") {
		return p
	}
	out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, `printf '%s' "$HOME"`)
	if err != nil || len(out) == 0 {
		return p
	}
	return strings.TrimRight(string(out), "/") + "/" + p[2:]
}

// appendFile 在文件末尾追加内容；文件不存在时新建。
func appendFile(file, content string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	existing, _ := os.ReadFile(file)
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		content = "\n" + content
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(content)
	return err
}
