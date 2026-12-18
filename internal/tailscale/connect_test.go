package tailscale

import (
	"strings"
	"testing"
)

func TestLocalLoginURL(t *testing.T) {
	var opened string
	open := func(link string) error { opened = link; return nil }
	stream := `{"BackendState":"NeedsLogin","AuthURL":"https://login.tailscale.com/a/testing"}
 {"BackendState":"Running"}`
	if err := readLogin(t.Context(), strings.NewReader(stream), open); err != nil || opened != "https://login.tailscale.com/a/testing" {
		t.Fatal(opened, err)
	}
	for _, text := range []string{`{"AuthURL":"file:///local-private"}`, `{"Error":"private"}`, "invalid"} {
		opened = ""
		if err := readLogin(t.Context(), strings.NewReader(text), open); err == nil || opened != "" || strings.Contains(err.Error(), "private") {
			t.Fatal("login response exposed or opened", text)
		}
	}
}
