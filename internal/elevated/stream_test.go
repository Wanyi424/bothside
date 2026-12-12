package elevated

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"bothside/internal/ops"
)

type recorder struct{ got []string }

func (r *recorder) Step(title string)              { r.got = append(r.got, "step:"+title) }
func (r *recorder) Log(kind ops.Kind, text string) { r.got = append(r.got, string(kind)+":"+text) }

func TestFollowForwardsChildProgress(t *testing.T) {
	file := filepath.Join(t.TempDir(), "task.json.log")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	child := &fileLogger{f: f}
	child.Step("安装")
	child.Log(ops.KindStdout, "第一行")

	rec := &recorder{}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { follow(file, rec, stop); close(done) }()
	child.Log(ops.KindError, "失败了")
	f.Close()
	close(stop)
	<-done

	want := []string{"step:安装", "out:第一行", "error:失败了"}
	if !slices.Equal(rec.got, want) {
		t.Fatalf("got %q", rec.got)
	}
}
