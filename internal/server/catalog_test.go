//go:build !windows

package server

import (
	"bothside/internal/ops"
	"bothside/internal/remote"
	"bothside/internal/shares"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 用进程替身检查 CLI 的参数和标准输入，目录操作发生在独立的临时文件夹。
func TestHostRoundTrip(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("Host build\n HostName build.invalid\n Port 2222\n User ci\n"), 0600); err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{
		"ssh": `for arg; do :; done
cd "$QA_HOME" || exit 8
exec sh -c "$arg"`,
		"docker": `if [ "$1" = ps ]; then printf 'docs\timage:stable\n'; exit 0; fi
[ "$1" = exec ] && [ "$2" = -i ] && [ "$3" = docs ] || exit 11
shift 3
cd "$QA_HOME" || exit 8
exec "$@"`,
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(home, name), []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	t.Setenv("QA_HOME", home)
	f := &testSync{fakeLister: &fakeLister{}}
	s := newServerWithLister(t, f)
	s.opts.System = &sshHome{dir: home}
	ssh, err := remote.FindSSH()
	if err != nil {
		t.Fatal(err)
	}
	s.opts.Files = remote.Files{SSH: ssh}
	s.opts.Shares = &shares.Service{Mutagen: f, Store: s.opts.Store, Folders: s.opts.Files}
	request := func(method, url, body string, want int) []byte {
		t.Helper()
		rec := s.do(t, false, call{host: localHost, method: method, path: "/api/" + url, body: body})
		if rec.Code != want {
			t.Fatalf("%s %d %s", url, rec.Code, rec.Body)
		}
		return rec.Body.Bytes()
	}
	for _, method := range []string{"ssh", "docker"} {
		var catalog map[string][]deviceView
		if err := json.Unmarshal(request("GET", "hosts/catalog?method="+method, "", 200), &catalog); err != nil || len(catalog[method]) != 1 {
			t.Fatal(catalog, err)
		}
		h := catalog[method][0]
		data, _ := json.Marshal(hostInput{Method: method, Alias: h.Alias, Name: h.Name})
		var created struct {
			ID string `json:"opId"`
		}
		if err := json.Unmarshal(request("POST", "hosts", string(data), 202), &created); err != nil {
			t.Fatal(err)
		}
		op, _ := s.opts.Ops.Get(created.ID)
		select {
		case <-op.Done():
		case <-time.After(8 * time.Second):
			t.Fatal("timeout")
		}
		result, _ := op.Snapshot(0)
		if result.Status != ops.Succeeded {
			t.Fatal(result.Error)
		}
		d, ok := s.opts.Store.Get().Device(result.DeviceID)
		if !ok || d.Home != home || d.Method != method || d.Alias != h.Alias {
			t.Fatal(d)
		}
		data, _ = json.Marshal(map[string]string{"parent": home, "name": "test ' " + method})
		request("POST", "fs/"+d.ID+"/mkdir", string(data), http.StatusOK)
		list := request("GET", "fs/"+d.ID, "", http.StatusOK)
		if !strings.Contains(string(list), "test ' "+method) {
			t.Fatal(string(list))
		}
		request("DELETE", "hosts/"+d.ID, "{}", http.StatusOK)
		if _, err := os.Stat(filepath.Join(home, "test ' "+method)); err != nil {
			t.Fatal("removed a directory")
		}
	}
}
