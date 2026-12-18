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
	"bothside/internal/i18n"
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
		return blocked(prereq(StepMac))
	case w.SSH == nil:
		return (StepState{Status: StatusError, text: tr("找不到 ssh 程序", "SSH client not found"),
			detail: tr(`请在 Windows 设置的"可选功能"里安装"OpenSSH 客户端"。`, "Install “OpenSSH Client” under “Optional features” in Windows Settings.")}).in(i18n.Zh)
	}

	if cfg.Mac.SSHAlias != "" {
		if err := w.SSH.Ping(ctx, cfg.Mac.SSHAlias); err != nil {
			return failed(tr("别名 %s 无法免密登录 Mac", "Passwordless SSH to the Mac failed for alias %s", cfg.Mac.SSHAlias), err)
		}
		w.recordFingerprint(ctx, cfg)
		return done(tr("可以免密登录 Mac（SSH 别名 %s）", "Passwordless SSH to the Mac works with alias %s", cfg.Mac.SSHAlias), nil)
	}

	// 沿用 Windows 上已有的、指向这台 Mac 的别名。
	if h, ok := w.existingMacAlias(ctx, cfg); ok {
		if err := w.SSH.Ping(ctx, h.Alias); err == nil {
			if err := w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Mac.SSHAlias = h.Alias }); err != nil {
				return failed(tr("保存配置失败", "Could not save the settings"), err)
			}
			w.recordFingerprint(ctx, w.Store.Get())
			return done(tr("检测到已有的配置，沿用 SSH 别名 %s", "Using existing SSH alias %s", h.Alias), nil)
		}
	}
	hosts := w.windowsSSHHosts()
	return todo(tr("需要配置 Windows 免密登录 Mac", "Set up passwordless SSH from Windows to Mac"),
		tr("bothside 会在这台 Windows 上生成一把专用密钥，用你输入的 Mac 登录密码登录一次，把密钥放到 Mac 上。密码只用这一次，不会保存。",
			"bothside will generate an SSH key on this PC and use your Mac password once to install the public key on your Mac. Your password won’t be saved."),
		map[string]any{"host": cfg.Mac.TailscaleIP, "defaultAlias": defaultMacAlias, "defaultAliasTaken": sshconf.HasAlias(hosts, defaultMacAlias)})
}

func (w *Wizard) runWinToMac(ctx context.Context, input json.RawMessage) error {
	var in struct {
		Password    string `json:"password"`
		Fingerprint string `json:"fingerprint"`
		Alias       string `json:"alias"`
	}
	if err := decode(ctx, input, &in); err != nil {
		return err
	}
	if in.Password == "" {
		return inputErr(ctx, "请输入 Mac 的登录密码", "Enter the Mac password")
	}
	if in.Alias == "" {
		in.Alias = defaultMacAlias
	}
	if err := sshconf.CheckAliasIn(in.Alias, i18n.From(ctx)); err != nil {
		return &InputError{Message: err.Error()}
	}
	cfg := w.Store.Get()
	if cfg.Mac.TailscaleIP == "" || cfg.Mac.User == "" {
		return inputErr(ctx, "请先完成「选择 Mac」", "Finish “Choose a Mac” first.")
	}
	d := config.Device{Alias: in.Alias, Host: cfg.Mac.TailscaleIP, Port: 22, User: cfg.Mac.User, Method: "tailscale"}
	if err := w.PrepareHost(ctx, &d, in.Fingerprint, true, in.Password); err != nil {
		return err
	}
	ops.From(ctx).Step(i18n.T(ctx, "测试免密登录", "Test passwordless SSH"))
	if err := w.SSH.Ping(ctx, in.Alias); err != nil {
		return fmt.Errorf(i18n.T(ctx, "配置完成，但测试登录失败：%w", "Setup finished, but the SSH test failed: %w"), err)
	}
	return w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) {
		c.Mac.SSHAlias = in.Alias
		c.Mac.HostKeyFingerprint = d.Fingerprint
	})
}

// ensureWindowsKey 返回 Windows 上 bothside 专用密钥的公钥；密钥不存在时生成一把。
func ensureWindowsKey(ctx context.Context, sshDir string, sys interface{ RestrictToUser(file, sid string) error }, sid string) (string, error) {
	priv := filepath.Join(sshDir, macKeyName)
	if data, err := os.ReadFile(priv + ".pub"); err == nil {
		if _, statErr := os.Stat(priv); statErr == nil {
			ops.Info(ctx, i18n.F(ctx, "沿用已有的密钥 %s", "Reusing the existing key %s", priv))
			return strings.TrimSpace(string(data)), nil
		}
	}
	if _, err := os.Stat(priv); err == nil {
		return "", errors.New(i18n.F(ctx, "%s 已经存在，但缺少对应的 .pub 公钥文件。为避免覆盖，请把它移走后重试",
			"%s has no matching .pub file. Move the existing key to a safe location and try again.", priv))
	}
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return "", err
	}
	privPEM, pub, err := generateKey("bothside-windows-to-mac")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(priv, privPEM, 0o600); err != nil {
		return "", fmt.Errorf(i18n.T(ctx, "保存密钥失败：%w", "Could not save the key: %w"), err)
	}
	if err := sys.RestrictToUser(priv, sid); err != nil {
		return "", err
	}
	if err := os.WriteFile(priv+".pub", []byte(pub+"\n"), 0o644); err != nil {
		return "", fmt.Errorf(i18n.T(ctx, "保存公钥失败：%w", "Could not save the public key: %w"), err)
	}
	ops.Info(ctx, i18n.F(ctx, "已生成新的 ED25519 密钥 %s（私钥只有你的账户能读取）", "Generated a new ED25519 key %s (only your account can read the private key)", priv))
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

// 主机身份在密码认证前验证。密码只用于这次 SSH 握手，不写入配置和操作日志。
func installKeyWithPassword(ctx context.Context, addr, user, password, pub string, expected ssh.PublicKey) error {
	log := ops.From(ctx)
	answer := func(_, _ string, questions []string, _ []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range answers {
			answers[i] = password
		}
		return answers, nil
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(password), ssh.KeyboardInteractive(answer)},
		HostKeyCallback: ssh.FixedHostKey(expected),
		Timeout:         10 * time.Second,
	}
	client, err := dialSSH(ctx, addr, cfg)
	if err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			return inputErr(ctx, "登录失败，请核对用户名和密码", "Sign-in failed. Check the username and password.")
		}
		return fmt.Errorf(i18n.T(ctx, "SSH 连接失败：%w", "SSH connection failed: %w"), err)
	}
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	log.Log(ops.KindStdout, i18n.T(ctx, "登录成功", "Signed in successfully"))
	log.Log(ops.KindCommand, i18n.T(ctx, "安装本机公钥", "Install the public key from this PC"))
	log.Log(ops.KindInput, authorizeScript)
	if out, err := sess.CombinedOutput(remote.RemoteCommand(authorizeScript, pub)); err != nil {
		return fmt.Errorf(i18n.T(ctx, "写入远端公钥失败：%v：%s", "Could not write the public key on the remote computer: %v: %s"), err, strings.TrimSpace(string(out)))
	}
	log.Log(ops.KindStdout, i18n.T(ctx, "公钥已写入远端 ~/.ssh/authorized_keys", "The public key was written to ~/.ssh/authorized_keys on the remote computer"))
	return nil
}

func dialSSH(ctx context.Context, addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	d := net.Dialer{Timeout: cfg.Timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(cfg.Timeout)
	if t, ok := ctx.Deadline(); ok && t.Before(deadline) {
		deadline = t
	}
	_ = conn.SetDeadline(deadline)
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// fetchHostKey 在获取主机公钥后立即终止握手，不发送认证信息。
func fetchHostKey(ctx context.Context, addr string) (ssh.PublicKey, error) {
	var key ssh.PublicKey
	cfg := &ssh.ClientConfig{User: "bothside", Timeout: 10 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			key = k
			return errors.New("已读取主机身份")
		}}
	_, err := dialSSH(ctx, addr, cfg)
	if key == nil {
		return nil, fmt.Errorf(i18n.T(ctx, "无法读取 %s 的主机指纹：%w", "Could not read the host fingerprint for %s: %w"), addr, err)
	}
	return key, nil
}

func HostFingerprint(ctx context.Context, host string, port uint16) (string, error) {
	key, err := fetchHostKey(ctx, net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return "", err
	}
	return ssh.FingerprintSHA256(key), nil
}

func trustHost(file, addr string, key ssh.PublicKey, lang i18n.Lang) error {
	if _, err := os.Stat(file); err == nil {
		cb, err := knownhosts.New(file)
		if err != nil {
			return fmt.Errorf(lang.T("无法读取主机身份记录：%w", "Could not read the host identity records: %w"), err)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return err
		}
		n, _ := net.LookupPort("tcp", port)
		err = cb(addr, &net.TCPAddr{IP: net.ParseIP(host), Port: n}, key)
		if err == nil {
			return nil
		}
		var keyErr *knownhosts.KeyError
		if !errors.As(err, &keyErr) || len(keyErr.Want) > 0 {
			return errors.New(lang.F("%s 的主机身份与已保存记录不一致，请核对 %s", "The host identity of %s does not match the saved record. Check %s", addr, file))
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return appendFile(file, knownhosts.Line([]string{addr}, key)+"\n")
}

func (w *Wizard) PrepareHost(ctx context.Context, d *config.Device, accepted string, authorize bool, password string) error {
	if !remote.ValidHost(d.Host) || !remote.ValidUser(d.User) || d.Port == 0 {
		return errors.New(i18n.T(ctx, "请检查 SSH 主机、端口和用户名", "Check the hostname, port, and SSH username."))
	}
	if accepted == "" {
		return errors.New(i18n.T(ctx, "请核对主机指纹", "Confirm the host fingerprint"))
	}
	addr := net.JoinHostPort(d.Host, fmt.Sprint(d.Port))
	log := ops.From(ctx)
	log.Step(i18n.T(ctx, "核对 SSH 主机身份", "Verify the SSH host identity"))
	key, err := fetchHostKey(ctx, addr)
	if err != nil {
		return err
	}
	if ssh.FingerprintSHA256(key) != accepted {
		return errors.New(i18n.T(ctx, "主机指纹发生变化，请重新核对", "The host fingerprint has changed. Verify it again"))
	}
	d.Fingerprint = accepted
	u, err := w.System.User()
	if err != nil {
		return err
	}
	dir := filepath.Join(u.Home, ".ssh")
	lang := i18n.From(ctx)
	if err := trustHost(filepath.Join(dir, "known_hosts"), addr, key, lang); err != nil {
		return err
	}
	if !authorize {
		return nil
	}
	if d.Alias == "" {
		d.Alias = "bothside-" + strings.TrimPrefix(d.ID, "host-")
	}
	if err := sshconf.CheckAliasIn(d.Alias, i18n.From(ctx)); err != nil {
		return err
	}
	hosts := w.windowsSSHHosts()
	old, exists := findAlias(hosts, d.Alias)
	if exists && !strings.EqualFold(old.Target(), d.Host) {
		return errors.New(lang.F("别名 %s 已指向其他主机", "Alias %s already points to another host", d.Alias))
	}
	log.Step(i18n.T(ctx, "准备本机专用 SSH 密钥", "Prepare this computer's dedicated SSH key"))
	pub, err := ensureWindowsKey(ctx, dir, w.System, u.SID)
	if err != nil {
		return err
	}
	log.Step(i18n.T(ctx, "使用远程账户密码安装公钥", "Install the public key using the remote account password"))
	if err := installKeyWithPassword(ctx, addr, d.User, password, pub, key); err != nil {
		return err
	}
	if exists {
		return nil
	}
	log.Step(i18n.F(ctx, "追加 SSH 别名 %s", "Add the SSH alias %s", d.Alias))
	block := sshconf.Block("设备连接", d.Alias,
		sshconf.Option{Key: "HostName", Value: d.Host},
		sshconf.Option{Key: "Port", Value: fmt.Sprint(d.Port)},
		sshconf.Option{Key: "User", Value: d.User},
		sshconf.Option{Key: "IdentityFile", Value: "~/.ssh/" + macKeyName},
		sshconf.Option{Key: "IdentitiesOnly", Value: "yes"},
		sshconf.Option{Key: "BatchMode", Value: "yes"},
		sshconf.Option{Key: "StrictHostKeyChecking", Value: "yes"})
	return appendFile(filepath.Join(dir, "config"), block)
}

func (w *Wizard) recordFingerprint(ctx context.Context, cfg config.Config) {
	if cfg.Mac.HostKeyFingerprint != "" || cfg.Mac.TailscaleIP == "" {
		return
	}
	if key, err := fetchHostKey(ctx, net.JoinHostPort(cfg.Mac.TailscaleIP, "22")); err == nil {
		_ = w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Mac.HostKeyFingerprint = ssh.FingerprintSHA256(key) })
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
		return blocked(prereq(StepWinToMac))
	case cfg.Windows.TailscaleIP == "" || cfg.Windows.User == "":
		return blocked(prereq(StepTailscale))
	}
	if cfg.Windows.MacSideKey != "" {
		if _, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, `test -f "$1" && test -f "$1.pub"`, cfg.Windows.MacSideKey); err == nil {
			return done(tr("将使用 Mac 上的密钥 %s", "Using the SSH key %s on the Mac", cfg.Windows.MacSideKey), nil)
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
			return failed(tr("无法在 Mac 上检查已有的密钥", "Could not check the existing keys on the Mac"), err)
		}
		key = strings.TrimSpace(string(out))
	}
	if key != "" {
		if err := w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Windows.MacSideKey = key }); err != nil {
			return failed(tr("保存配置失败", "Could not save the settings"), err)
		}
		return done(tr("检测到 Mac 上已有可以使用的密钥：%s", "Found an existing SSH key on the Mac: %s", key), nil)
	}
	return todo(tr("需要在 Mac 上生成一把登录 Windows 用的密钥", "Create an SSH key on the Mac to connect to Windows"),
		tr("bothside 会通过刚打通的 Windows → Mac 连接，在 Mac 上生成 ~/.ssh/"+winKeyName+"。已有同名密钥时直接沿用。",
			"bothside will use the newly set up Windows → Mac connection to generate ~/.ssh/"+winKeyName+" on the Mac. An existing key with the same name is reused."), nil)
}

func (w *Wizard) runMacKey(ctx context.Context) error {
	cfg := w.Store.Get()
	if cfg.Mac.SSHAlias == "" {
		return &InputError{Message: prereq(StepWinToMac).in(i18n.From(ctx))}
	}
	ops.From(ctx).Step(i18n.T(ctx, "在 Mac 上生成密钥（已有同名密钥时沿用）", "Create an SSH key on the Mac or reuse the existing key"))
	out, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, genMacKeyScript)
	if err != nil {
		return fmt.Errorf(i18n.T(ctx, "在 Mac 上生成密钥失败：%w", "Could not generate a key on the Mac: %w"), err)
	}
	key := strings.TrimSpace(string(out))
	return w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Windows.MacSideKey = key })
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
		return blocked(prereq(StepWinToMac))
	case cfg.Windows.MacSideKey == "":
		return blocked(prereq(StepMacKey))
	}
	if cfg.Windows.MacSideAlias != "" {
		if err := w.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, cfg.Windows.MacSideAlias); err != nil {
			return failed(tr("Mac 上的别名 %s 无法免密登录 Windows", "Passwordless SSH from the Mac to Windows failed for alias %s", cfg.Windows.MacSideAlias), err)
		}
		return done(tr("Mac 可以免密登录 Windows：在 Mac 终端输入 ssh %s", "Passwordless SSH to Windows is ready. Run ssh %s in Terminal on your Mac.", cfg.Windows.MacSideAlias), nil)
	}
	if h, ok := w.existingWinAlias(ctx, cfg); ok {
		if err := w.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, h.Alias); err == nil {
			if err := w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Windows.MacSideAlias = h.Alias }); err != nil {
				return failed(tr("保存配置失败", "Could not save the settings"), err)
			}
			return done(tr("检测到 Mac 上已有的别名，沿用：在 Mac 终端输入 ssh %s", "Using the existing SSH alias. Run ssh %s in Terminal on your Mac.", h.Alias), nil)
		}
	}
	hosts, _ := w.macSSHHosts(ctx, cfg)
	return todo(tr("需要在 Mac 上配置登录 Windows 的别名", "Set up an SSH alias on the Mac to connect to Windows"),
		tr("bothside 会在 Mac 的 SSH 配置末尾追加一个别名，并记录这台 Windows 的主机身份。之后在 Mac 终端输入 ssh 加别名就能登录。",
			"bothside will add an SSH alias and save the Windows host key on the Mac. You can then connect by running ssh followed by the alias in Terminal."),
		map[string]any{"defaultAlias": defaultWinAlias, "defaultAliasTaken": sshconf.HasAlias(hosts, defaultWinAlias)})
}

func (w *Wizard) runMacToWin(ctx context.Context, input json.RawMessage) error {
	var in struct {
		Alias string `json:"alias"`
	}
	if err := decode(ctx, input, &in); err != nil {
		return err
	}
	if in.Alias == "" {
		in.Alias = defaultWinAlias
	}
	if err := sshconf.CheckAliasIn(in.Alias, i18n.From(ctx)); err != nil {
		return &InputError{Message: err.Error()}
	}
	cfg := w.Store.Get()
	if err := w.configureMacAlias(ctx, cfg, in.Alias); err != nil {
		return err
	}
	return w.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.Windows.MacSideAlias = in.Alias; c.Mac.ReverseDisabled = false })
}

func (w *Wizard) configureMacAlias(ctx context.Context, cfg config.Config, alias string) error {
	if cfg.Mac.SSHAlias == "" || cfg.Windows.MacSideKey == "" || cfg.Windows.TailscaleIP == "" {
		return inputErr(ctx, "请先完成前面的步骤", "Finish the earlier steps first")
	}
	log := ops.From(ctx)
	lang := i18n.From(ctx)
	log.Step(i18n.T(ctx, "读取 Mac 的 SSH 配置", "Read the SSH configuration on the Mac"))
	hosts, err := w.macSSHHosts(ctx, cfg)
	if err != nil {
		return fmt.Errorf(i18n.T(ctx, "读取 Mac 的 SSH 配置失败：%w", "Could not read the SSH configuration on the Mac: %w"), err)
	}
	if h, ok := findAlias(hosts, alias); ok && h.Target() != cfg.Windows.TailscaleIP {
		return inputErr(ctx, "Mac 的 SSH 配置里已经有名为 %s 的别名，指向别的地址。请换一个别名",
			"The SSH alias %s on your Mac points to another address. Choose a different alias.", alias)
	}

	// 1. 在 Mac 上记录这台 Windows 的主机身份（通过本机握手读取，不需要管理员权限）。
	log.Step(i18n.T(ctx, "读取这台 Windows 的主机身份", "Read the host identity of this Windows computer"))
	key, err := fetchHostKey(ctx, "127.0.0.1:22")
	if err != nil {
		return fmt.Errorf(lang.T("%w。请先完成「%s」，确认 Windows 的 SSH 服务正在运行",
			"%w. Complete “%s” and make sure the Windows SSH service is running."), err, stepTitle(StepWindowsSSH, lang))
	}
	keyLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	log.Step(i18n.T(ctx, "在 Mac 的 known_hosts 里记录这台 Windows", "Save the Windows host key in known_hosts on the Mac"))
	if _, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, macKnownHostsScript, cfg.Windows.TailscaleIP, keyLine); err != nil {
		return fmt.Errorf(i18n.T(ctx, "在 Mac 上记录 Windows 的主机身份失败：%w", "Could not record the Windows host identity on the Mac: %w"), err)
	}

	// 2. 在 Mac 的 SSH 配置末尾追加别名。
	log.Step(i18n.F(ctx, "在 Mac 的 SSH 配置末尾追加别名 %s", "Append the alias %s to the SSH configuration on the Mac", alias))
	if sshconf.HasAlias(hosts, alias) {
		log.Log(ops.KindInfo, i18n.T(ctx, "已经有这个别名并且指向这台 Windows，不再追加", "The alias already points to this PC. No changes needed."))
	} else {
		block := sshconf.Block("Mac → Windows", alias,
			sshconf.Option{Key: "HostName", Value: cfg.Windows.TailscaleIP},
			sshconf.Option{Key: "User", Value: cfg.Windows.User},
			sshconf.Option{Key: "IdentityFile", Value: cfg.Windows.MacSideKey},
			sshconf.Option{Key: "IdentitiesOnly", Value: "yes"},
		)
		if _, err := w.SSH.Run(ctx, cfg.Mac.SSHAlias, macAppendConfigScript(block)); err != nil {
			return fmt.Errorf(i18n.T(ctx, "写入 Mac 的 SSH 配置失败：%w", "Could not write the SSH configuration on the Mac: %w"), err)
		}
	}

	// 3. 测试反向登录。
	log.Step(i18n.T(ctx, "测试从 Mac 登录 Windows", "Test signing in to Windows from the Mac"))
	if err := w.SSH.PingFrom(ctx, cfg.Mac.SSHAlias, alias); err != nil {
		return fmt.Errorf(i18n.T(ctx, "配置完成，但测试登录失败：%w", "Setup finished, but the SSH test failed: %w"), err)
	}
	return nil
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
