package app

import (
	"testing"

	"bothside/internal/sessions"
)

func TestConflictNotice(t *testing.T) {
	seen := map[conflictKey]bool{}
	views := []sessions.View{
		{ID: "a", Name: "甲", Conflicts: []sessions.ConflictView{{Path: "x"}, {Path: "y"}}},
		{ID: "b", Name: "乙", Conflicts: []sessions.ConflictView{{Path: "x"}, {Path: "z"}}},
	}
	if got := conflictNotice(views, seen); got != "甲：x\n甲：y\n乙：x\n……共 4 个" {
		t.Fatalf("通知内容错误：%q", got)
	}
	if got := conflictNotice(views, seen); got != "" {
		t.Fatalf("已计入总数的冲突不应重复提醒：%q", got)
	}
	views[0].Conflicts = append(views[0].Conflicts, sessions.ConflictView{Path: "new"})
	if got := conflictNotice(views, seen); got != "甲：new" {
		t.Fatalf("应只提醒新增的冲突：%q", got)
	}
}
