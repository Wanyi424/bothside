package app

import (
	"testing"

	"bothside/internal/i18n"
	"bothside/internal/mutagen"
)

func TestConflictNotice(t *testing.T) {
	seen := map[conflictKey]bool{}
	list := []mutagen.Session{
		{Identifier: "a", Name: "甲", Conflicts: []mutagen.Conflict{{Root: "x"}, {Root: "y"}}},
		{Identifier: "b", Name: "乙", Conflicts: []mutagen.Conflict{{Root: "x"}, {Root: "z"}}},
	}
	title, body := conflictNotice(list, seen, i18n.Zh)
	if title != "bothside · 发现 4 个新冲突" || body != "甲：x\n甲：y\n乙：x" {
		t.Fatalf("通知内容错误：%q %q", title, body)
	}
	if title, body := conflictNotice(list, seen, i18n.Zh); title != "" || body != "" {
		t.Fatalf("已计入总数的冲突不应重复提醒：%q %q", title, body)
	}
	list[0].Conflicts = append(list[0].Conflicts, mutagen.Conflict{Root: "new"})
	if _, got := conflictNotice(list, seen, i18n.Zh); got != "甲：new" {
		t.Fatalf("应只提醒新增的冲突：%q", got)
	}
}

func TestConflictNoticeFollowsTrayLanguage(t *testing.T) {
	seen := map[conflictKey]bool{}
	list := []mutagen.Session{{Identifier: "a", Name: "Docs", Conflicts: []mutagen.Conflict{{Root: ""}}}}
	title, body := conflictNotice(list, seen, i18n.En)
	if title != "bothside · 1 new sync conflict" || body != "Docs · (entire folder)" {
		t.Fatal(title, body)
	}
	if _, got := conflictNotice(list, seen, i18n.Zh); got != "" {
		t.Fatalf("切换语言不应重复通知：%q", got)
	}
	list[0].Conflicts = append(list[0].Conflicts, mutagen.Conflict{Root: "中文.md"}, mutagen.Conflict{Root: "file.txt"})
	title, body = conflictNotice(list, seen, i18n.En)
	if title != "bothside · 2 new sync conflicts" || body != "Docs · 中文.md\nDocs · file.txt" {
		t.Fatal(title, body)
	}
}
