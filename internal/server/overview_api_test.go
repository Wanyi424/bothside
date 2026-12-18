package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"bothside/internal/health"
	"bothside/internal/i18n"
	"bothside/internal/ops"
	"bothside/internal/sessions"
)

func TestCheckReportsFailedStepAndSupersedesOlderRead(t *testing.T) {
	s := newTestServer(t)
	sub := s.hub.subscribe()
	defer s.hub.unsubscribe(sub)
	started, release := make(chan struct{}), make(chan struct{})
	partial := make(chan struct{})
	resume := make(chan struct{})
	s.opts.Health = func(ctx context.Context, _ SessionLister, report health.Progress) health.Overview {
		if report == nil {
			close(started)
			<-release
			return health.Overview{CheckedAt: time.Now(), MacToWindows: health.Item{State: "ok"}}
		}
		var o health.Overview
		log := ops.From(ctx)
		log.Step("反向登录")
		o.MacToWindows = health.Item{State: "error", Text: "登录超时"}
		report(o, o.MacToWindows)
		close(partial)
		<-resume
		log.Step("同步服务")
		o.SyncService = health.Item{State: "ok"}
		report(o, o.SyncService)
		o.CheckedAt = time.Now()
		return o
	}
	get := call{method: "GET", host: localHost, path: "/api/overview"}
	older := make(chan []byte, 1)
	go func() { older <- s.do(t, false, get).Body.Bytes() }()
	<-started
	post := call{method: "POST", host: localHost, path: "/api/overview/check", body: "{}"}
	rec := s.do(t, false, post)
	<-partial
	var progress health.Overview
	if err := json.Unmarshal(s.hub.take(sub)["overview"], &progress); err != nil || !progress.Checking || progress.MacToWindows.State != "error" {
		t.Errorf("未推送检测进度：%+v %v", progress, err)
	}
	if s.do(t, false, post).Code != http.StatusConflict {
		t.Error("并发的手动检测会相互覆盖")
	}
	close(resume)
	snap := waitOpDone(t, s, rec)
	if snap.Status != ops.Failed || len(snap.Steps) != 2 || snap.Steps[0].Status != ops.StepFailed || snap.Steps[1].Status != ops.StepDone || snap.Result == nil {
		t.Errorf("检测失败后仍应检查同步服务并保留结果：%+v", snap)
	}
	close(release)
	for _, data := range [][]byte{s.hub.take(sub)["overview"], <-older, s.do(t, false, get).Body.Bytes()} {
		var v health.Overview
		if err := json.Unmarshal(data, &v); err != nil || v.Checking || v.MacToWindows.State != "error" || v.SyncService.State != "ok" {
			t.Errorf("检测结果被覆盖：%s %v", data, err)
		}
	}
}

func TestOverviewFreshRead(t *testing.T) {
	s := newTestServer(t)
	calls := 0
	s.opts.Health = func(context.Context, SessionLister, health.Progress) health.Overview {
		calls++
		return health.Overview{CheckedAt: time.Now(), SetupDone: calls > 1}
	}
	for i, query := range []string{"", "", "?fresh=1", ""} {
		rec := s.do(t, false, call{method: "GET", host: localHost, path: "/api/overview" + query})
		var v health.Overview
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || v.SetupDone != (i >= 2) {
			t.Errorf("第 %d 次读取没有拿到预期结果：%s", i+1, rec.Body)
		}
	}
	if calls != 2 {
		t.Errorf("实际检测了 %d 次", calls)
	}
}

func TestOverviewReusesSessionsExceptForManualCheck(t *testing.T) {
	lister := &fakeLister{}
	s := newServerWithLister(t, lister)
	s.opts.Health = func(ctx context.Context, l SessionLister, report health.Progress) health.Overview {
		if _, err := l.List(ctx); err != nil {
			t.Errorf("读取会话失败：%v", err)
		}
		return health.Overview{CheckedAt: time.Now()}
	}
	s.do(t, false, call{method: "GET", host: localHost, path: "/api/sessions"})
	s.do(t, false, call{method: "GET", host: localHost, path: "/api/overview"})
	if lister.calls != 1 {
		t.Fatalf("自动检测未复用会话查询，调用了 %d 次", lister.calls)
	}
	rec := s.do(t, false, call{method: "POST", host: localHost, path: "/api/overview/check", body: "{}"})
	waitOpDone(t, s, rec)
	if lister.calls != 2 {
		t.Fatalf("手动测试应直接读取最新会话，调用了 %d 次", lister.calls)
	}
}

func TestOverviewRefreshIntervals(t *testing.T) {
	s := newTestServer(t)
	ok := health.Item{State: "ok"}
	v := health.Overview{Devices: ok, WindowsToMac: ok, MacToWindows: ok, SyncService: ok, Shares: &sessions.Summary{}}
	calls := 0
	s.opts.Health = func(context.Context, SessionLister, health.Progress) health.Overview {
		calls++
		return v
	}
	check := func(age time.Duration, want int) {
		t.Helper()
		s.overview.entry(i18n.Zh).at = time.Now().Add(-age)
		s.do(t, false, call{method: "GET", host: localHost, path: "/api/overview"})
		if calls != want {
			t.Fatalf("上次检测距今 %v，检测次数 %d，预期 %d", age, calls, want)
		}
	}
	s.overview.entry(i18n.Zh).value = v
	check(time.Minute, 0)
	check(2*time.Minute, 1)
	s.overview.entry(i18n.Zh).value.MacToWindows.State = "error"
	check(20*time.Second, 1)
	check(30*time.Second, 2)
	s.overview.entry(i18n.Zh).value.Shares = &sessions.Summary{Disconnected: 1}
	check(30*time.Second, 3)
}
