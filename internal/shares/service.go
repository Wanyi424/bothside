package shares

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"

	"bothside/internal/config"
	"bothside/internal/mutagen"
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/sessions"
)

// Mutagen 是本模块用到的 Mutagen 操作。正式运行时就是 *mutagen.Client。
type Mutagen interface {
	List(ctx context.Context) ([]mutagen.Session, error)
	Create(ctx context.Context, spec mutagen.CreateSpec) error
	Terminate(ctx context.Context, id string) error
	Pause(ctx context.Context, id string) error
	Resume(ctx context.Context, id string) error
	Flush(ctx context.Context, id string) error
}

// Folders 检查两边的文件夹是否存在、是否为空。
type Folders interface {
	LocalFolderState(dir string) (exists, empty bool, err error)
	MacFolderState(ctx context.Context, host, dir string) (exists, empty bool, err error)
}

// Service 执行共享目录的各种操作。修改类操作一次只执行一个，避免互相干扰。
type Service struct {
	Store   *config.Store
	Mutagen Mutagen
	Folders Folders
	// OnChange 在会话发生变化后调用，用来清空会话列表的缓存。
	OnChange func()

	mu sync.Mutex
}

// CreateRequest 是添加共享目录时用户填写的内容。
type CreateRequest struct {
	Name        string   `json:"name"`
	WindowsPath string   `json:"windowsPath"`
	MacPath     string   `json:"macPath"`
	IgnoreVCS   bool     `json:"ignoreVcs"`
	Ignores     []string `json:"ignores"`
}

func (r *CreateRequest) clean() {
	r.Name = strings.TrimSpace(r.Name)
	r.WindowsPath = CleanWindowsPath(r.WindowsPath)
	r.MacPath = CleanMacPath(r.MacPath)
	r.Ignores = CleanIgnores(r.Ignores)
}

// Check 是添加前检查的结果。Errors 会阻止创建；Warnings 需要用户确认后才能继续。
type Check struct {
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

// CheckError 表示添加前检查没有通过。
type CheckError struct{ Check Check }

func (e *CheckError) Error() string { return strings.Join(e.Check.Errors, "；") }

// Preflight 在添加共享目录前做检查，见 docs/design.md 第 17.3 节。
func (s *Service) Preflight(ctx context.Context, req CreateRequest) (Check, error) {
	req.clean()
	check := Check{Errors: []string{}, Warnings: []string{}}
	fail := func(format string, args ...any) { check.Errors = append(check.Errors, fmt.Sprintf(format, args...)) }

	cfg := s.Store.Get()
	if cfg.Mac.SSHAlias == "" {
		fail("还没有完成新手向导，bothside 还不知道怎么连接 Mac")
		return check, nil
	}
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return check, explain("读取同步会话", err)
	}

	if err := CheckName(req.Name); err != nil {
		fail("%v", err)
	} else if nameTaken(req.Name, list, cfg) {
		fail("已经有名为\"%s\"的共享目录了，请换一个名称", req.Name)
	}

	winOK, macOK := false, false
	winEmpty, macEmpty := false, false
	if !IsWindowsAbs(req.WindowsPath) {
		fail("请选择 Windows 上的文件夹")
	} else if exists, empty, err := s.Folders.LocalFolderState(req.WindowsPath); err != nil {
		fail("无法读取 Windows 文件夹 %s：%v", req.WindowsPath, err)
	} else if !exists {
		fail("Windows 文件夹不存在：%s", req.WindowsPath)
	} else {
		winOK, winEmpty = true, empty
	}
	if !strings.HasPrefix(req.MacPath, "/") {
		fail("请选择 Mac 上的文件夹")
	} else if exists, empty, err := s.Folders.MacFolderState(ctx, cfg.Mac.SSHAlias, req.MacPath); err != nil {
		fail("无法读取 Mac 文件夹 %s：%v", req.MacPath, err)
	} else if !exists {
		fail("Mac 文件夹不存在：%s", req.MacPath)
	} else {
		macOK, macEmpty = true, empty
	}

	for _, used := range usedPaths(list, cfg) {
		if winOK && used.windows != "" && Overlaps(req.WindowsPath, used.windows, `\`) {
			fail("Windows 文件夹和已有的共享目录\"%s\"（%s）重叠：同一个文件夹，或者一个包含另一个", used.name, used.windows)
		}
		if macOK && used.mac != "" && Overlaps(req.MacPath, used.mac, "/") {
			fail("Mac 文件夹和已有的共享目录\"%s\"（%s）重叠：同一个文件夹，或者一个包含另一个", used.name, used.mac)
		}
	}

	if winOK && macOK && !winEmpty && !macEmpty {
		check.Warnings = append(check.Warnings,
			"两边的文件夹里都已经有文件。首次同步会合并两边的内容；同名但内容不同的文件会成为冲突，需要你手动处理。")
	}
	return check, nil
}

// Create 添加共享目录：检查通过后新建 Mutagen 会话，再写进配置文件。
func (s *Service) Create(ctx context.Context, req CreateRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	log := ops.From(ctx)
	req.clean()
	log.Step("再次检查名称和两边的文件夹")
	check, err := s.Preflight(ctx, req)
	if err != nil {
		return err
	}
	if len(check.Errors) > 0 {
		return &CheckError{Check: check}
	}
	share := config.Share{
		Name:        req.Name,
		WindowsPath: req.WindowsPath,
		MacPath:     req.MacPath,
		IgnoreVCS:   req.IgnoreVCS,
		Ignores:     req.Ignores,
	}
	cfg := s.Store.Get()
	log.Step("创建同步会话（会先连接 Mac；第一次连接时 Mutagen 要在 Mac 上安装它的小助手，可能需要几十秒）")
	if err := s.Mutagen.Create(ctx, shareSpec(share, cfg.Mac.SSHAlias, false)); err != nil {
		return explain("创建同步会话", err)
	}
	log.Step("写进 bothside 的配置文件")
	return s.saveShare(share)
}

// Delete 删除会话：只停止同步，两边的文件都保留。bothside 管理的会话同时从配置文件里删除。
func (s *Service) Delete(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	log := ops.From(ctx)
	log.Step("查找同步会话")
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	log.Step("停止并删除同步会话（两边的文件都保留）")
	if err := s.Mutagen.Terminate(ctx, id); err != nil {
		return explain("删除同步会话", err)
	}
	if isManaged(sess) {
		log.Step("从 bothside 的配置文件里删除")
		return s.Store.Update(func(c *config.Config) { c.RemoveShare(sess.Name) })
	}
	return nil
}

// RemoveMissing 从配置文件里删除一个"未运行"的共享目录（Mutagen 里已经没有对应的会话）。
func (s *Service) RemoveMissing(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	if _, ok := s.Store.Get().FindShare(name); !ok {
		return fmt.Errorf("配置文件里没有名为\"%s\"的共享目录", name)
	}
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return explain("读取同步会话", err)
	}
	for _, sess := range list {
		if sess.Name == name {
			return fmt.Errorf("\"%s\"还在运行，请用\"删除\"按钮", name)
		}
	}
	return s.Store.Update(func(c *config.Config) { c.RemoveShare(name) })
}

// Pause 暂停会话。
func (s *Service) Pause(ctx context.Context, id string) error {
	defer s.changed()
	return explainIf("暂停", s.Mutagen.Pause(ctx, id))
}

// Resume 恢复会话。
func (s *Service) Resume(ctx context.Context, id string) error {
	defer s.changed()
	return explainIf("恢复", s.Mutagen.Resume(ctx, id))
}

// Flush 让会话立即检查两边的变化并同步。
func (s *Service) Flush(ctx context.Context, id string) error {
	defer s.changed()
	return explainIf("立即同步", s.Mutagen.Flush(ctx, id))
}

// UpdateIgnores 修改 bothside 管理的会话的忽略规则。Mutagen 不支持修改已有会话，
// 所以删除后按新设置重建；重建失败时按原设置恢复。
func (s *Service) UpdateIgnores(ctx context.Context, id string, ignoreVCS bool, ignores []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	ops.From(ctx).Step("读取同步会话现在的设置")
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	if !isManaged(sess) {
		return errors.New("这是手动创建的会话，需要先\"接管\"才能修改设置")
	}
	ignores = CleanIgnores(ignores)
	old := specFromSession(sess, sess.Labels)
	next := old
	next.IgnoreVCS = vcsFlag(ignoreVCS)
	next.Ignores = ignores
	if err := s.replace(ctx, sess, old, next); err != nil {
		return err
	}
	share := shareFromSession(sess)
	share.IgnoreVCS = ignoreVCS
	share.Ignores = ignores
	ops.From(ctx).Step("写进 bothside 的配置文件")
	return s.saveShare(share)
}

// Adopt 接管手动创建的会话：按原样重建，并加上 bothside 的标签、写进配置文件。
func (s *Service) Adopt(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	ops.From(ctx).Step("读取同步会话现在的设置")
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	if isManaged(sess) {
		return errors.New("这个会话已经由 bothside 管理了")
	}
	if reason := sessions.AdoptBlockReason(sess, s.Store.Get()); reason != "" {
		return errors.New(reason)
	}
	labels := maps.Clone(sess.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels[sessions.ManagedLabelKey] = sessions.ManagedLabelValue

	old := specFromSession(sess, sess.Labels)
	next := specFromSession(sess, labels)
	if err := s.replace(ctx, sess, old, next); err != nil {
		return err
	}
	ops.From(ctx).Step("写进 bothside 的配置文件")
	return s.saveShare(shareFromSession(sess))
}

// Recreate 按配置文件重新创建一个"未运行"的共享目录。
func (s *Service) Recreate(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	cfg := s.Store.Get()
	share, ok := cfg.FindShare(name)
	if !ok {
		return fmt.Errorf("配置文件里没有名为\"%s\"的共享目录", name)
	}
	if cfg.Mac.SSHAlias == "" {
		return errors.New("还没有完成新手向导，bothside 还不知道怎么连接 Mac")
	}
	ops.From(ctx).Step("确认这个共享目前没有在运行")
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return explain("读取同步会话", err)
	}
	for _, sess := range list {
		if sess.Name == name {
			return fmt.Errorf("\"%s\"已经在运行了，不需要重新创建", name)
		}
	}
	ops.From(ctx).Step("按配置文件创建同步会话")
	return explainIf("重新创建同步会话", s.Mutagen.Create(ctx, shareSpec(share, cfg.Mac.SSHAlias, false)))
}

// replace 删除会话并按 next 重建；重建失败时按 old 恢复原会话。两边的文件始终不受影响。
func (s *Service) replace(ctx context.Context, sess mutagen.Session, old, next mutagen.CreateSpec) error {
	log := ops.From(ctx)
	log.Step("停止原来的同步会话（两边的文件不受影响）")
	if err := s.Mutagen.Terminate(ctx, sess.Identifier); err != nil {
		return explain("删除原会话", err)
	}
	log.Step("按新设置创建同步会话")
	if err := s.Mutagen.Create(ctx, next); err != nil {
		log.Step("新设置没有成功，按原来的设置恢复")
		if rollbackErr := s.Mutagen.Create(ctx, old); rollbackErr != nil {
			return fmt.Errorf("按新设置重建失败：%v；按原设置恢复也失败了：%v。两边的文件都没有受影响，"+
				"可以等 Mac 能连上后，用原来的设置重新添加这个共享目录", explain("", err), explain("", rollbackErr))
		}
		return fmt.Errorf("按新设置重建失败，已经按原设置恢复：%v", explain("", err))
	}
	return nil
}

func (s *Service) find(ctx context.Context, id string) (mutagen.Session, error) {
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return mutagen.Session{}, explain("读取同步会话", err)
	}
	for _, sess := range list {
		if sess.Identifier == id {
			return sess, nil
		}
	}
	return mutagen.Session{}, errors.New("找不到这个同步会话，它可能已经被删除了，请刷新页面")
}

func (s *Service) saveShare(share config.Share) error {
	if err := s.Store.Update(func(c *config.Config) { c.PutShare(share) }); err != nil {
		return fmt.Errorf("同步会话已经建好，但写入配置文件失败：%w", err)
	}
	return nil
}

func (s *Service) changed() {
	if s.OnChange != nil {
		s.OnChange()
	}
}

func isManaged(sess mutagen.Session) bool {
	return sess.Labels[sessions.ManagedLabelKey] == sessions.ManagedLabelValue
}

func nameTaken(name string, list []mutagen.Session, cfg config.Config) bool {
	if _, ok := cfg.FindShare(name); ok {
		return true
	}
	for _, sess := range list {
		if sess.Name == name {
			return true
		}
	}
	return false
}

type usedPath struct{ name, windows, mac string }

// usedPaths 列出已经被共享的文件夹：所有会话的本机一端、连到同一台 Mac 的远程一端，以及配置文件里的共享目录。
func usedPaths(list []mutagen.Session, cfg config.Config) []usedPath {
	var out []usedPath
	for _, sess := range list {
		u := usedPath{name: sess.Name}
		for _, ep := range []mutagen.Endpoint{sess.Alpha, sess.Beta} {
			switch {
			case ep.Protocol == "local":
				u.windows = CleanWindowsPath(ep.Path)
			case ep.Protocol == "ssh" && ep.Host == cfg.Mac.SSHAlias:
				u.mac = CleanMacPath(ep.Path)
			}
		}
		if u.name == "" {
			u.name = sess.Identifier
		}
		out = append(out, u)
	}
	for _, share := range cfg.Shares {
		out = append(out, usedPath{name: share.Name, windows: CleanWindowsPath(share.WindowsPath), mac: CleanMacPath(share.MacPath)})
	}
	return out
}

// shareSpec 按配置文件里的共享目录生成新建会话的设置。
func shareSpec(share config.Share, macAlias string, paused bool) mutagen.CreateSpec {
	return mutagen.CreateSpec{
		Name:      share.Name,
		Labels:    map[string]string{sessions.ManagedLabelKey: sessions.ManagedLabelValue},
		Mode:      share.SyncMode(),
		Alpha:     share.WindowsPath,
		Beta:      macAlias + ":" + share.MacPath,
		IgnoreVCS: vcsFlag(share.IgnoreVCS),
		Ignores:   share.Ignores,
		Paused:    paused,
	}
}

// specFromSession 按现有会话生成一模一样的新建设置（标签可以替换）。
func specFromSession(sess mutagen.Session, labels map[string]string) mutagen.CreateSpec {
	mode := sess.Mode
	if mode == "" {
		mode = "two-way-safe" // Mutagen 的默认模式
	}
	return mutagen.CreateSpec{
		Name:      sess.Name,
		Labels:    labels,
		Mode:      mode,
		Alpha:     sess.Alpha.Path,
		Beta:      sess.Beta.Host + ":" + sess.Beta.Path,
		IgnoreVCS: sess.Ignore.VCS,
		Ignores:   sess.Ignore.Paths,
		Paused:    sess.Paused,
	}
}

func shareFromSession(sess mutagen.Session) config.Share {
	share := config.Share{
		Name:        sess.Name,
		WindowsPath: sess.Alpha.Path,
		MacPath:     sess.Beta.Path,
		IgnoreVCS:   sess.Ignore.VCS != nil && *sess.Ignore.VCS,
		Ignores:     append([]string{}, sess.Ignore.Paths...),
	}
	if sess.Mode != "" && sess.Mode != "two-way-safe" {
		share.Mode = sess.Mode
	}
	return share
}

// vcsFlag：勾选"忽略版本控制目录"时传 --ignore-vcs；不勾选时什么都不传，使用 Mutagen 的默认行为。
func vcsFlag(ignore bool) *bool {
	if !ignore {
		return nil
	}
	return &ignore
}

// explain 给 Mutagen 的错误加上中文说明。
func explain(action string, err error) error {
	prefix := ""
	if action != "" {
		prefix = action + "失败："
	}
	switch {
	case errors.Is(err, mutagen.ErrDaemonNotRunning):
		return fmt.Errorf("%sMutagen 同步服务没有运行，请先在总览页启动同步服务（原始信息：%v）", prefix, err)
	case errors.Is(err, mutagen.ErrVersionMismatch):
		return fmt.Errorf("%s正在运行的同步服务版本和 bothside 内置的不一致，请在总览页重启同步服务（原始信息：%v）", prefix, err)
	}
	if hint := remote.ErrorHint(err.Error()); hint != "" {
		return fmt.Errorf("%s%s（原始信息：%v）", prefix, hint, err)
	}
	return fmt.Errorf("%s%v", prefix, err)
}

func explainIf(action string, err error) error {
	if err == nil {
		return nil
	}
	return explain(action, err)
}
