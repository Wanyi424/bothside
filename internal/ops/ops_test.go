package ops

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestLineWriter(t *testing.T) {
	var got []string
	w := NewLineWriter(func(s string) { got = append(got, s) }, func(b []byte) string { return "decoded" })
	w.Write([]byte("one\r\ntw"))
	w.Write([]byte("o\nthree\r"))
	w.Write([]byte("\nfour\rfive  \n\n\xff\xfe\nlast"))
	w.Flush()
	want := []string{"one", "two", "three", "four", "five", "decoded", "last"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func wait(t *testing.T, op *Op) {
	t.Helper()
	select {
	case <-op.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("操作没有结束")
	}
}

func TestOpLifecycle(t *testing.T) {
	m := NewManager(nil)
	var changes atomic.Int32
	m.OnChange = func() { changes.Add(1) }

	op := m.Start("test", "测试", time.Minute, func(ctx context.Context, op *Op) (any, error) {
		From(ctx).Step("第一步")
		From(ctx).Log(KindStdout, "a\nb")
		From(ctx).Step("第二步")
		return "ok", nil
	})
	wait(t, op)
	snap, _ := op.Snapshot(0)
	if snap.Status != Succeeded || snap.Result != "ok" {
		t.Fatalf("状态 %s 结果 %v", snap.Status, snap.Result)
	}
	if len(snap.Steps) != 2 || snap.Steps[0].Status != StepDone || snap.Steps[1].Status != StepDone {
		t.Fatalf("步骤 %+v", snap.Steps)
	}
	// 两个步骤标题各占一行，再加两行输出。
	if snap.Steps[0].FirstSeq != 1 || snap.Steps[1].FirstSeq != 4 {
		t.Fatalf("步骤起始行 %+v", snap.Steps)
	}
	if snap.LastSeq != 4 || len(snap.Lines) != 4 {
		t.Fatalf("行数 %d %d", snap.LastSeq, len(snap.Lines))
	}
	later, _ := op.Snapshot(3)
	if len(later.Lines) != 1 || later.Lines[0].Seq != 4 {
		t.Fatalf("只取新行：%+v", later.Lines)
	}
	if changes.Load() == 0 {
		t.Fatal("没有通知变化")
	}
}

func TestSearchOperations(t *testing.T) {
	m := NewManager(nil)
	op := m.Start("test", "测试连接", time.Minute, func(ctx context.Context, op *Op) (any, error) {
		op.SetShareName("Studio")
		op.Step("登录 Mac")
		op.Log(KindStdout, "Host connected")
		return nil, nil
	})
	wait(t, op)
	for _, q := range []string{"连接", "登录 mac", " HOST Conn ", "studio"} {
		if got := m.Search(q); len(got) != 1 || got[0].ID != op.ID() || got[0].ShareName != "Studio" {
			t.Fatalf("搜索 %q：%+v", q, got)
		}
	}
	if got := m.Search("其他操作"); len(got) != 0 {
		t.Fatalf("不匹配的操作 %+v", got)
	}
}

func TestOpFailedAndCanceled(t *testing.T) {
	m := NewManager(nil)
	failed := m.Start("test", "失败", time.Minute, func(ctx context.Context, op *Op) (any, error) {
		op.Step("会失败的一步")
		return nil, errors.New("出错了")
	})
	wait(t, failed)
	snap, _ := failed.Snapshot(0)
	if snap.Status != Failed || snap.Error != "出错了" || snap.Steps[0].Status != StepFailed {
		t.Fatalf("%+v", snap)
	}

	started := make(chan struct{})
	canceled := m.Start("test", "取消", time.Minute, func(ctx context.Context, op *Op) (any, error) {
		op.Step("等待")
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	<-started
	canceled.Cancel()
	wait(t, canceled)
	if s := canceled.Status(); s != Canceled {
		t.Fatalf("状态 %s", s)
	}
}

func TestSnapshotAfterDroppedLines(t *testing.T) {
	m := NewManager(nil)
	op := m.Start("test", "很长的输出", time.Minute, func(ctx context.Context, op *Op) (any, error) {
		for i := 0; i < maxLines+10; i++ {
			op.Log(KindStdout, "x")
		}
		return nil, nil
	})
	wait(t, op)
	snap, _ := op.Snapshot(0)
	if snap.Dropped != 10 || len(snap.Lines) != maxLines || snap.Lines[0].Seq != 11 {
		t.Fatalf("dropped %d lines %d first %d", snap.Dropped, len(snap.Lines), snap.Lines[0].Seq)
	}
	tail, _ := op.Snapshot(snap.LastSeq - 2)
	if len(tail.Lines) != 2 {
		t.Fatalf("tail %d", len(tail.Lines))
	}
}

func TestLogWrapAndResume(t *testing.T) {
	op := &Op{}
	const last = 2*maxLines + 3
	for i := 1; i <= last; i++ {
		op.Log(KindStdout, "line "+strconv.Itoa(i)+".")
	}
	for _, after := range []int{0, last - maxLines, last - 5, last - 1, last, last + 1} {
		snap, _ := op.Snapshot(after)
		skip := max(after, last-maxLines)
		if snap.Dropped != last-maxLines || snap.LastSeq != last || snap.Lines == nil || len(snap.Lines) != max(0, last-skip) {
			t.Fatalf("after=%d, dropped=%d, last=%d, lines=%d", after, snap.Dropped, snap.LastSeq, len(snap.Lines))
		}
		for i, line := range snap.Lines {
			if line.Seq != skip+i+1 || line.Text != "line "+strconv.Itoa(line.Seq)+"." {
				t.Fatalf("after=%d, line[%d]=%+v", after, i, line)
			}
		}
	}
	if op.matchesLocked("line 5003.") || !op.matchesLocked("line 5004.") || !op.matchesLocked("line 10003.") {
		t.Error("搜索未限定在保留的日志内")
	}
	old, changed := op.Snapshot(0)
	op.Log(KindStdout, "next")
	select {
	case <-changed:
	default:
		t.Fatal("没有通知等待中的页面")
	}
	tail, next := op.Snapshot(last)
	if len(tail.Lines) != 1 || tail.Lines[0].Text != "next" || old.Lines[0].Seq != last-maxLines+1 || next == changed || next == nil {
		t.Fatal("增量日志、历史快照或下一次通知不正确")
	}
}

func TestManagerKeepsRecent(t *testing.T) {
	m := NewManager(nil)
	m.keep = 3
	var last *Op
	for i := 0; i < 6; i++ {
		last = m.Start("test", "op", time.Minute, func(ctx context.Context, op *Op) (any, error) { return nil, nil })
		wait(t, last)
	}
	if n := len(m.List()); n != 4 { // 第 6 个开始时裁剪：保留 3 个已结束的，加上它自己
		t.Fatalf("保留了 %d 个", n)
	}
	if _, ok := m.Get(last.ID()); !ok {
		t.Fatal("找不到最新的操作")
	}
}
