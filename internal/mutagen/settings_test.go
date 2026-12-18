package mutagen

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"bothside/internal/i18n"
)

func TestUnsupportedSettings(t *testing.T) {
	// 作者电脑上的真实会话：只用了模式和"忽略版本控制目录"，可以接管。
	plain := `[{"identifier":"a","alpha":{"protocol":"local","path":"D:\\x","connected":true,"ignore":{},"watch":{}},
	  "beta":{"protocol":"ssh","host":"mac-dev","path":"/x","connected":false},
	  "mode":"two-way-safe","ignore":{"vcs":true,"paths":["*.tmp"]},"symlink":{},"watch":{},"permissions":{},"compression":{},
	  "name":"t","labels":{"k":"v"},"paused":false,"status":"watching"}]`
	list, err := parseList([]byte(plain), i18n.Zh)
	if err != nil {
		t.Fatal(err)
	}
	if got := list[0].UnsupportedSettings; len(got) != 0 {
		t.Errorf("普通会话不应有无法还原的设置：%v", got)
	}

	// 用了其他设置的会话：不能接管。
	custom := `[{"identifier":"b","alpha":{"protocol":"local","path":"D:\\x","watch":{"mode":"force-poll"}},
	  "beta":{"protocol":"ssh","host":"h","path":"/x","environment":{"A":"1"}},
	  "mode":"two-way-safe","ignore":{"syntax":"docker"},"permissions":{"defaultFileMode":420},"probeMode":"assume",
	  "status":"watching"}]`
	list, err = parseList([]byte(custom), i18n.Zh)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha.watch.mode", "beta.environment", "ignore.syntax", "permissions.defaultFileMode", "probeMode"}
	if got := list[0].UnsupportedSettings; !reflect.DeepEqual(got, want) {
		t.Errorf("无法还原的设置 = %v，应为 %v", got, want)
	}
}

func TestCreateSpecArgs(t *testing.T) {
	yes := true
	spec := CreateSpec{
		Name:      "项目-1",
		Labels:    map[string]string{"managed-by": "bothside", "a": "b"},
		Mode:      "two-way-safe",
		Alpha:     `D:\my code\x`,
		Beta:      "bothside-mac:/Users/a/my code/x",
		IgnoreVCS: &yes,
		Ignores:   []string{"build/", "*.log"},
	}
	got := strings.Join(spec.Args(), "|")
	want := "sync|create|--no-global-configuration|--name|项目-1|--mode|two-way-safe|--label|a=b|--label|managed-by=bothside|" +
		"--ignore-vcs|--ignore|build/|--ignore|*.log|D:\\my code\\x|bothside-mac:/Users/a/my code/x"
	if got != want {
		t.Errorf("参数 =\n%s\n应为\n%s", got, want)
	}

	no := false
	spec = CreateSpec{Name: "n", Mode: "one-way-replica", Alpha: "a", Beta: "b", IgnoreVCS: &no, Paused: true}
	if got := strings.Join(spec.Args(), " "); !strings.Contains(got, "--no-ignore-vcs") || !strings.Contains(got, "--paused") {
		t.Errorf("参数缺少 --no-ignore-vcs 或 --paused：%s", got)
	}
}

func TestClassify(t *testing.T) {
	base := errors.New("mutagen sync list 失败")
	if err := classify(base, "Error: unable to connect to daemon: client/daemon version mismatch (daemon restart recommended)"); !errors.Is(err, ErrVersionMismatch) {
		t.Error("应识别为版本不一致")
	}
	if err := classify(base, "Error: unable to connect to daemon: connection timed out (is the daemon running?)"); !errors.Is(err, ErrDaemonNotRunning) {
		t.Error("应识别为同步服务没有运行")
	}
	if err := classify(base, "Error: unable to locate session"); errors.Is(err, ErrDaemonNotRunning) || errors.Is(err, ErrVersionMismatch) {
		t.Error("其他错误不应被归类")
	}
}
