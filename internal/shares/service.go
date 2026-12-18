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
type CheckError struct{ Check Check }

func (e *CheckError) Error() string { return strings.Join(e.Check.Errors, "；") }

func (s *Service) Preflight(ctx context.Context, req CreateRequest) (Check, error) {
	return s.check(ctx, req.share(), s.Store.Get())
}

func (s *Service) check(ctx context.Context, share config.Share, cfg config.Config) (Check, error) {
	result := Check{Errors: []string{}, Warnings: []string{}}
	fail := func(f string, args ...any) { result.Errors = append(result.Errors, fmt.Sprintf(f, args...)) }
	a, b := share.Locations()
	left, lok := cfg.Device(a.DeviceID)
	right, rok := cfg.Device(b.DeviceID)
	if !lok || !rok {
		if share.Alpha.DeviceID == "" && share.Beta.DeviceID == "" {
			fail("找不到旧版新手向导配置的 Mac，请先添加连接")
		} else {
			fail("请选择已保存的设备")
		}
		return result, nil
	}
	switch share.SyncMode() {
	case "two-way-safe", "two-way-resolved", "one-way-safe", "one-way-replica":
	default:
		fail("不支持的同步模式")
		return result, nil
	}
	list, err := s.Mutagen.List(ctx)
	if err != nil {
		return result, explain("读取同步会话", err)
	}
	if err := CheckName(share.Name); err != nil {
		fail("%v", err)
	} else if nameTaken(share.Name, list, cfg) {
		fail("已经有名为%q的共享目录了，请换一个名称", share.Name)
	}
	if left.SameTarget(right) && intersects(left, a.Path, b.Path) {
		fail("同一设备上的两个目录不能相同或互相包含。")
	}
	used := usedPaths(list, cfg)
	inspect := func(d config.Device, dir string) bool {
		if strings.ContainsRune(dir, 0) || d.Method == "local" && !IsWindowsAbs(dir) || d.Method != "local" && !strings.HasPrefix(dir, "/") {
			fail("请选择 %s 上的文件夹", d.Name)
			return false
		}
		for _, slot := range used {
			if d.SameTarget(slot.device) && intersects(d, dir, slot.path) {
				fail("%s 文件夹和已有的共享目录%q（%s）重叠：同一个文件夹，或者一个包含另一个", d.Name, slot.name, slot.path)
				return false
			}
		}
		exists, empty, e := s.Folders.FolderState(ctx, d, dir)
		if e != nil {
			fail("无法读取 %s 文件夹 %s：%v", d.Name, dir, e)
		} else if !exists {
			fail("%s 文件夹不存在：%s", d.Name, dir)
		}
		return exists && !empty
	}
	fullA, fullB := inspect(left, a.Path), inspect(right, b.Path)
	if len(result.Errors) == 0 {
		var warning string
		switch share.SyncMode() {
		case "one-way-replica":
			warning = "以左侧为准，右侧的不同文件会被覆盖，多余文件会被删除。"
		case "two-way-resolved":
			warning = "两端出现冲突时，用左侧版本覆盖右侧，包括删除操作。"
		case "two-way-safe":
			if fullA && fullB {
				warning = "两个文件夹都有内容。首次同步会合并两端内容，同名且不同的文件会保留为冲突。"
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
	log.Step("再次检查名称和两边的文件夹")
	check, err := s.check(ctx, share, cfg)
	if err != nil {
		return err
	}
	if len(check.Errors) > 0 {
		return &CheckError{Check: check}
	}
	if len(check.Warnings) > 0 && !req.Confirmed && (share.Alpha.DeviceID != "" || share.SyncMode() != "two-way-safe") {
		return errors.New("请重新检查两端目录并确认同步方式。")
	}
	spec, err := shareSpec(share, cfg)
	if err != nil {
		return err
	}
	log.Step("连接两端并创建同步会话")
	if err := s.Mutagen.Create(ctx, spec); err != nil {
		return explain("创建同步会话", err)
	}
	log.Step("保存同步任务")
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
	if sess.Managed() {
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

func (s *Service) FlushWait(ctx context.Context, id string) error {
	defer s.changed()
	op := ops.From(ctx)
	op.Step("请求 Mutagen 检查两端并等待本轮同步")
	if err := s.Mutagen.FlushWait(ctx, id); err != nil {
		return explain("同步并等待", err)
	}
	op.Step("读取本轮同步结果")
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	view := sessions.Views([]mutagen.Session{sess}, s.Store.Get())[0]
	if view.State == "issues" || view.State == "halted" || view.State == "disconnected" {
		return fmt.Errorf("检查结束，%s", view.StateText)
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

	ops.From(ctx).Step("读取同步会话现在的设置")
	sess, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	if !sess.Managed() {
		return errors.New("这是手动创建的会话，需要先\"接管\"才能修改设置")
	}
	cfg := s.Store.Get()
	if reason := sessions.AdoptBlockReason(sess, cfg); reason != "" {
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
	if sess.Managed() {
		return errors.New("这个会话已经由 bothside 管理了")
	}
	if reason := sessions.AdoptBlockReason(sess, s.Store.Get()); reason != "" {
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
	ops.From(ctx).Step("写进 bothside 的配置文件")
	return s.saveShare(shareFromSession(sess, s.Store.Get()))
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
	spec, err := shareSpec(share, cfg)
	if err != nil {
		return err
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
	return explainIf("重新创建同步会话", s.Mutagen.Create(ctx, spec))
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
				"可以等两端连上后，用原来的设置重新添加这个共享目录", explain("", err), explain("", rollbackErr))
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

func shareSpec(share config.Share, cfg config.Config) (mutagen.CreateSpec, error) {
	a, b := share.Locations()
	left, lok := cfg.Device(a.DeviceID)
	right, rok := cfg.Device(b.DeviceID)
	if !lok || !rok || a.Path == "" || b.Path == "" {
		return mutagen.CreateSpec{}, errors.New("找不到任务原来的设备或路径，请先核对连接")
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
