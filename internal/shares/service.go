package shares

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"

	"bothside/internal/config"
	"bothside/internal/i18n"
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
	FlushWait(ctx context.Context, id string) error
}

// Folders 检查两边的文件夹是否存在、是否为空。
type Folders interface {
	FolderState(ctx context.Context, device config.Device, dir string) (exists, empty bool, err error)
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
	Name        string          `json:"name"`
	Alpha       config.Location `json:"alpha"`
	Beta        config.Location `json:"beta"`
	Mode        string          `json:"mode"`
	Confirmed   bool            `json:"confirmed"`
	WindowsPath string          `json:"windowsPath"`
	MacPath     string          `json:"macPath"`
	IgnoreVCS   bool            `json:"ignoreVcs"`
	Ignores     []string        `json:"ignores"`
}

func (r CreateRequest) share() config.Share {
	v := config.Share{Name: strings.TrimSpace(r.Name), Mode: r.Mode, IgnoreVCS: r.IgnoreVCS, Ignores: CleanIgnores(r.Ignores)}
	if r.Alpha.DeviceID == "" && r.Beta.DeviceID == "" {
		v.WindowsPath = CleanWindowsPath(r.WindowsPath)
		v.MacPath = CleanMacPath(r.MacPath)
	} else {
		v.Alpha = normalize(r.Alpha)
		v.Beta = normalize(r.Beta)
	}
	return v
}

func normalize(l config.Location) config.Location {
	if l.DeviceID == config.LocalID {
		l.Path = CleanWindowsPath(l.Path)
	} else {
		l.Path = CleanMacPath(l.Path)
	}
	return l
}

type Check struct {
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}
type CheckError struct {
	Check Check
	lang  i18n.Lang
}

func (e *CheckError) Error() string { return strings.Join(e.Check.Errors, e.lang.T("；", "\n")) }

func (s *Service) Preflight(ctx context.Context, req CreateRequest) (Check, error) {
	return s.check(ctx, req.share(), s.Store.Get())
}

func (s *Service) check(ctx context.Context, share config.Share, cfg config.Config) (Check, error) {
	result := Check{Errors: []string{}, Warnings: []string{}}
	fail := func(zh, en string, args ...any) { result.Errors = append(result.Errors, i18n.F(ctx, zh, en, args...)) }
	a, b := share.Locations()
	left, lok := cfg.Device(a.DeviceID)
	right, rok := cfg.Device(b.DeviceID)
	if !lok || !rok {
		if share.Alpha.DeviceID == "" && share.Beta.DeviceID == "" {
			fail("找不到旧版新手向导配置的 Mac，请先添加连接", "The Mac configured by the old setup wizard was not found. Add the connection first")
		} else {
			fail("请选择已保存的设备", "Choose a saved device")
		}
		return result, nil
	}
	switch share.SyncMode() {
	case "two-way-safe", "two-way-resolved", "one-way-safe", "one-way-replica":
	default:
		fail("不支持的同步模式", "Unsupported sync mode")
		return result, nil
	}
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return result, explain(ctx, "读取同步会话", "read sync sessions", err)
	}
	if err := CheckName(share.Name, i18n.From(ctx)); err != nil {
		fail("%v", "%v", err)
	} else if nameTaken(share.Name, list, cfg) {
		fail("已经有名为%q的共享目录了，请换一个名称", "A task named %q already exists. Choose another name.", share.Name)
	}
	if left.SameTarget(right) && intersects(left, a.Path, b.Path) {
		fail("同一设备上的两个目录不能相同或互相包含。", "Choose two different folders. Neither folder can be inside the other.")
	}
	used := usedPaths(list, cfg)
	inspect := func(d config.Device, dir string) bool {
		if strings.ContainsRune(dir, 0) || d.Method == "local" && !IsWindowsAbs(dir) || d.Method != "local" && !strings.HasPrefix(dir, "/") {
			fail("请选择 %s 上的文件夹", "Choose a folder on %s", d.Name)
			return false
		}
		for _, slot := range used {
			if d.SameTarget(slot.device) && intersects(d, dir, slot.path) {
				fail("%s 文件夹和已有的共享目录%q（%s）重叠：同一个文件夹，或者一个包含另一个", "This folder on %s overlaps with task %q (%s). Choose a folder outside that path.", d.Name, slot.name, slot.path)
				return false
			}
		}
		exists, empty, e := s.Folders.FolderState(ctx, d, dir)
		if e != nil {
			fail("无法读取 %s 文件夹 %s：%v", "Cannot read %[2]s on %[1]s: %[3]v", d.Name, dir, e)
		} else if !exists {
			fail("%s 文件夹不存在：%s", "Folder not found on %s: %s", d.Name, dir)
		}
		return exists && !empty
	}
	fullA, fullB := inspect(left, a.Path), inspect(right, b.Path)
	if len(result.Errors) == 0 {
		var warning string
		switch share.SyncMode() {
		case "one-way-replica":
			warning = i18n.T(ctx, "以左侧为准，右侧的不同文件会被覆盖，多余文件会被删除。", "The right folder will mirror the left. Changes on the right will be overwritten and extra files will be deleted.")
		case "two-way-resolved":
			warning = i18n.T(ctx, "两端出现冲突时，用左侧版本覆盖右侧，包括删除操作。", "The left side takes priority in conflicts. A deletion on the left can remove a file you edited on the right.")
		case "two-way-safe":
			if fullA && fullB {
				warning = i18n.T(ctx, "两个文件夹都有内容。首次同步会合并两端内容，同名且不同的文件会保留为冲突。", "Both folders contain files. The first sync combines their contents. If two files at the same path differ, both versions are kept for review.")
			}
		}
		if warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}
	}
	return result, nil
}

func (s *Service) Create(ctx context.Context, req CreateRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()
	log := ops.From(ctx)
	share, cfg := req.share(), s.Store.Get()
	log.Step(i18n.T(ctx, "再次检查名称和两边的文件夹", "Check the name and both folders again"))
	check, err := s.check(ctx, share, cfg)
	if err != nil {
		return err
	}
	if len(check.Errors) > 0 {
		return &CheckError{Check: check, lang: i18n.From(ctx)}
	}
	if len(check.Warnings) > 0 && !req.Confirmed && (share.Alpha.DeviceID != "" || share.SyncMode() != "two-way-safe") {
		return errors.New(i18n.T(ctx, "请重新检查两端目录并确认同步方式。", "Check both folders again and confirm the sync mode."))
	}
	spec, err := shareSpec(ctx, share, cfg)
	if err != nil {
		return err
	}
	log.Step(i18n.T(ctx, "连接两端并创建同步会话", "Connect both sides and create the sync session"))
	if err := s.Mutagen.Create(ctx, spec); err != nil {
		return explain(ctx, "创建同步会话", "create the sync session", err)
	}
	log.Step(i18n.T(ctx, "保存同步任务", "Save the sync task"))
	return s.saveShare(ctx, share)
}

// Delete 删除会话：只停止同步，两边的文件都保留。bothside 管理的会话同时从配置文件里删除。
func (s *Service) Delete(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	log := ops.From(ctx)
	log.Step(i18n.T(ctx, "查找同步会话", "Find the sync session"))
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	log.Step(i18n.T(ctx, "停止并删除同步会话（两边的文件都保留）", "End the session and keep the files in both folders"))
	if err := s.Mutagen.Terminate(ctx, id); err != nil {
		return explain(ctx, "删除同步会话", "delete the sync session", err)
	}
	if sess.Managed() {
		log.Step(i18n.T(ctx, "从 bothside 的配置文件里删除", "Remove the task from the bothside configuration"))
		return s.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.RemoveShare(sess.Name) })
	}
	return nil
}

// RemoveMissing 从配置文件里删除一个"未运行"的共享目录（Mutagen 里已经没有对应的会话）。
func (s *Service) RemoveMissing(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	if _, ok := s.Store.Get().FindShare(name); !ok {
		return fmt.Errorf("%s", i18n.F(ctx, "配置文件里没有名为\"%s\"的共享目录", "No task named “%s” was found in the configuration", name))
	}
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return explain(ctx, "读取同步会话", "read sync sessions", err)
	}
	for _, sess := range list {
		if sess.Name == name {
			return fmt.Errorf("%s", i18n.F(ctx, "「%s」仍在运行，请选择「移除同步」", "“%s” is still running. Choose “Remove sync” to stop it.", name))
		}
	}
	return s.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.RemoveShare(name) })
}

// Pause 暂停会话。
func (s *Service) Pause(ctx context.Context, id string) error {
	defer s.changed()
	return explainIf(ctx, "暂停", "pause", s.Mutagen.Pause(ctx, id))
}

// Resume 恢复会话。
func (s *Service) Resume(ctx context.Context, id string) error {
	defer s.changed()
	return explainIf(ctx, "恢复", "resume", s.Mutagen.Resume(ctx, id))
}

// Flush 让会话立即检查两边的变化并同步。
func (s *Service) Flush(ctx context.Context, id string) error {
	defer s.changed()
	return explainIf(ctx, "立即同步", "sync now", s.Mutagen.Flush(ctx, id))
}

func (s *Service) FlushWait(ctx context.Context, id string) error {
	defer s.changed()
	op := ops.From(ctx)
	op.Step(i18n.T(ctx, "请求 Mutagen 检查两端并等待本轮同步", "Ask Mutagen to check both folders and wait for syncing to finish"))
	if err := s.Mutagen.FlushWait(ctx, id); err != nil {
		return explain(ctx, "同步并等待", "sync and wait", err)
	}
	op.Step(i18n.T(ctx, "读取本轮同步结果", "Read the sync results"))
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	view := sessions.ViewsIn([]mutagen.Session{sess}, s.Store.Get(), i18n.From(ctx))[0]
	if view.State == "issues" || view.State == "halted" || view.State == "disconnected" {
		return errors.New(i18n.F(ctx, "检查结束，%s", "Check finished: %s", view.StateText))
	}
	ops.Info(ctx, view.StateText)
	return nil
}

// UpdateIgnores 修改 bothside 管理的会话的忽略规则。Mutagen 不支持修改已有会话，
// 所以删除后按新设置重建；重建失败时按原设置恢复。
func (s *Service) UpdateIgnores(ctx context.Context, id string, ignoreVCS bool, ignores []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	ops.From(ctx).Step(i18n.T(ctx, "读取同步会话现在的设置", "Read the sync session's current settings"))
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	if !sess.Managed() {
		return errors.New(i18n.T(ctx, "这是手动创建的会话，需要先\"接管\"才能修改设置", "Choose “Take over session” before editing the settings for this session."))
	}
	cfg := s.Store.Get()
	if reason := sessions.AdoptBlockReasonIn(sess, cfg, i18n.From(ctx)); reason != "" {
		return errors.New(reason)
	}
	ignores = CleanIgnores(ignores)
	old := specFromSession(sess, sess.Labels)
	next := old
	next.IgnoreVCS = vcsFlag(ignoreVCS)
	next.Ignores = ignores
	if err := s.replace(ctx, sess, old, next); err != nil {
		return err
	}
	share := shareFromSession(sess, cfg)
	share.IgnoreVCS = ignoreVCS
	share.Ignores = ignores
	ops.From(ctx).Step(i18n.T(ctx, "写进 bothside 的配置文件", "Save the session settings in the bothside configuration"))
	return s.saveShare(ctx, share)
}

// Adopt 接管手动创建的会话：按原样重建，并加上 bothside 的标签、写进配置文件。
func (s *Service) Adopt(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	ops.From(ctx).Step(i18n.T(ctx, "读取同步会话现在的设置", "Read the sync session's current settings"))
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	if sess.Managed() {
		return errors.New(i18n.T(ctx, "这个会话已经由 bothside 管理了", "This session is already managed by bothside"))
	}
	if reason := sessions.AdoptBlockReasonIn(sess, s.Store.Get(), i18n.From(ctx)); reason != "" {
		return errors.New(reason)
	}
	labels := maps.Clone(sess.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels[mutagen.ManagedLabelKey] = mutagen.ManagedLabelValue

	old := specFromSession(sess, sess.Labels)
	next := specFromSession(sess, labels)
	if err := s.replace(ctx, sess, old, next); err != nil {
		return err
	}
	ops.From(ctx).Step(i18n.T(ctx, "写进 bothside 的配置文件", "Save the session settings in the bothside configuration"))
	return s.saveShare(ctx, shareFromSession(sess, s.Store.Get()))
}

// Recreate 按配置文件重新创建一个"未运行"的共享目录。
func (s *Service) Recreate(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.changed()

	cfg := s.Store.Get()
	share, ok := cfg.FindShare(name)
	if !ok {
		return fmt.Errorf("%s", i18n.F(ctx, "配置文件里没有名为\"%s\"的共享目录", "No task named “%s” was found in the configuration", name))
	}
	spec, err := shareSpec(ctx, share, cfg)
	if err != nil {
		return err
	}
	ops.From(ctx).Step(i18n.T(ctx, "确认这个共享目前没有在运行", "Check that the session is no longer running"))
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return explain(ctx, "读取同步会话", "read sync sessions", err)
	}
	for _, sess := range list {
		if sess.Name == name {
			return fmt.Errorf("%s", i18n.F(ctx, "\"%s\"已经在运行了，不需要重新创建", "\"%s\" is already running, so it does not need to be recreated", name))
		}
	}
	ops.From(ctx).Step(i18n.T(ctx, "按配置文件创建同步会话", "Create the sync session from the config file"))
	return explainIf(ctx, "重新创建同步会话", "recreate the sync session", s.Mutagen.Create(ctx, spec))
}

// replace 删除会话并按 next 重建；重建失败时按 old 恢复原会话。两边的文件始终不受影响。
func (s *Service) replace(ctx context.Context, sess mutagen.Session, old, next mutagen.CreateSpec) error {
	log := ops.From(ctx)
	log.Step(i18n.T(ctx, "停止原来的同步会话（两边的文件不受影响）", "Stop the original sync session (files on both sides are unaffected)"))
	if err := s.Mutagen.Terminate(ctx, sess.Identifier); err != nil {
		return explain(ctx, "删除原会话", "delete the original session", err)
	}
	log.Step(i18n.T(ctx, "按新设置创建同步会话", "Create the sync session with the new settings"))
	if err := s.Mutagen.Create(ctx, next); err != nil {
		log.Step(i18n.T(ctx, "新设置没有成功，按原来的设置恢复", "Restoring the previous settings after a failed update"))
		if rollbackErr := s.Mutagen.Create(ctx, old); rollbackErr != nil {
			return errors.New(i18n.F(ctx, "按新设置重建失败：%v；按原设置恢复也失败了：%v。两边的文件都没有受影响，"+
				"可以等两端连上后，用原来的设置重新添加这个共享目录",
				"Could not apply the new settings (%v) or restore the previous settings (%v). Files in both folders are safe. "+
					"Reconnect both devices, then recreate the task with the previous settings.",
				explain(ctx, "", "", err), explain(ctx, "", "", rollbackErr)))
		}
		return errors.New(i18n.F(ctx, "按新设置重建失败，已经按原设置恢复：%v", "Could not apply the new settings (%v). The previous settings have been restored.", explain(ctx, "", "", err)))
	}
	return nil
}

func (s *Service) find(ctx context.Context, id string) (mutagen.Session, error) {
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return mutagen.Session{}, explain(ctx, "读取同步会话", "read sync sessions", err)
	}
	for _, sess := range list {
		if sess.Identifier == id {
			return sess, nil
		}
	}
	return mutagen.Session{}, errors.New(i18n.T(ctx, "找不到这个同步会话，它可能已经被删除了，请刷新页面", "This session no longer exists. Refresh the page."))
}

func (s *Service) saveShare(ctx context.Context, share config.Share) error {
	if err := s.Store.UpdateWithLang(i18n.From(ctx), func(c *config.Config) { c.PutShare(share) }); err != nil {
		return fmt.Errorf(i18n.T(ctx, "同步会话已经建好，但写入配置文件失败：%w", "Session created, but bothside could not save the configuration: %w"), err)
	}
	return nil
}

func (s *Service) changed() {
	if s.OnChange != nil {
		s.OnChange()
	}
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

type usedPath struct {
	name, path string
	device     config.Device
}

func intersects(d config.Device, a, b string) bool {
	if d.Method == "local" {
		return Overlaps(CleanWindowsPath(a), CleanWindowsPath(b), `\`)
	}
	a, b = CleanMacPath(a), CleanMacPath(b)
	if d.OS == "mac" {
		return Overlaps(a, b, "/")
	}
	return a == b || strings.HasPrefix(a, withSep(b, "/")) || strings.HasPrefix(b, withSep(a, "/"))
}

// 同一会话的两端可以在同一台设备，必须分别记下两条路径。
func usedPaths(list []mutagen.Session, cfg config.Config) []usedPath {
	var out []usedPath
	for _, sess := range list {
		name := sess.Name
		if name == "" {
			name = sess.Identifier
		}
		for _, ep := range []mutagen.Endpoint{sess.Alpha, sess.Beta} {
			if d, ok := sessions.Resolve(ep, cfg); ok {
				out = append(out, usedPath{name, ep.Path, d})
			}
		}
	}
	for _, share := range cfg.Shares {
		a, b := share.Locations()
		for _, loc := range []config.Location{a, b} {
			if d, ok := cfg.Device(loc.DeviceID); ok {
				out = append(out, usedPath{share.Name, loc.Path, d})
			}
		}
	}
	return out
}

func shareSpec(ctx context.Context, share config.Share, cfg config.Config) (mutagen.CreateSpec, error) {
	a, b := share.Locations()
	left, lok := cfg.Device(a.DeviceID)
	right, rok := cfg.Device(b.DeviceID)
	if !lok || !rok || a.Path == "" || b.Path == "" {
		return mutagen.CreateSpec{}, errors.New(i18n.T(ctx, "找不到任务原来的设备或路径，请先核对连接", "Could not find the original device or folder for this task. Check the connection and path."))
	}
	return mutagen.CreateSpec{
		Name: share.Name, Labels: map[string]string{mutagen.ManagedLabelKey: mutagen.ManagedLabelValue},
		Mode: share.SyncMode(), Alpha: left.URL(a.Path), Beta: right.URL(b.Path),
		IgnoreVCS: vcsFlag(share.IgnoreVCS), Ignores: share.Ignores,
	}, nil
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
		Alpha:     sessions.EndpointURL(sess.Alpha),
		Beta:      sessions.EndpointURL(sess.Beta),
		IgnoreVCS: sess.Ignore.VCS,
		Ignores:   sess.Ignore.Paths,
		Paused:    sess.Paused,
	}
}

func shareFromSession(sess mutagen.Session, cfg config.Config) config.Share {
	left, _ := sessions.Resolve(sess.Alpha, cfg)
	right, _ := sessions.Resolve(sess.Beta, cfg)
	share := config.Share{
		Name:      sess.Name,
		Alpha:     config.Location{DeviceID: left.ID, Path: sess.Alpha.Path},
		Beta:      config.Location{DeviceID: right.ID, Path: sess.Beta.Path},
		IgnoreVCS: sess.Ignore.VCS != nil && *sess.Ignore.VCS,
		Ignores:   append([]string{}, sess.Ignore.Paths...),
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

// explain 按当前语言补充 Mutagen 的操作和错误说明。actionZh、actionEn 是正在做的操作（"读取同步会话"），可以为空。
func explain(ctx context.Context, actionZh, actionEn string, err error) error {
	lang := i18n.From(ctx)
	prefix := ""
	if actionZh != "" {
		prefix = lang.F("%s失败：", "Failed to %s: ", lang.T(actionZh, actionEn))
	}
	switch {
	case errors.Is(err, mutagen.ErrDaemonNotRunning):
		return errors.New(prefix + lang.T("Mutagen 同步服务未运行，请在「设置 → 同步服务」中启动。", "Mutagen is not running. Start it in Settings → Sync service."))
	case errors.Is(err, mutagen.ErrVersionMismatch):
		return errors.New(prefix + lang.T("正在运行的 Mutagen 与内置版本不一致，请重启同步服务。", "A different version of Mutagen is running. Restart the sync service."))
	}
	if hint := remote.ErrorHint(err.Error(), lang); hint != "" {
		return fmt.Errorf(lang.T("%s%s（原始信息：%v）", "%s%s (original message: %v)"), prefix, hint, err)
	}
	return fmt.Errorf("%s%v", prefix, err)
}

func explainIf(ctx context.Context, actionZh, actionEn string, err error) error {
	if err == nil {
		return nil
	}
	return explain(ctx, actionZh, actionEn, err)
}
