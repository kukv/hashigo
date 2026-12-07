package config

import (
	"strings"
	"testing"
)

func TestParseForward(t *testing.T) {
	got, err := ParseForward("15432:db.internal:5432")
	want := Forward{Type: ForwardLocal, Bind: "127.0.0.1", Port: 15432, DestHost: "db.internal", DestPort: 5432}
	if err != nil || got != want {
		t.Fatalf("ParseForward = %+v, %v", got, err)
	}
	for _, bad := range []string{"15432:db", "a:db:5432", "15432::5432", "99999:db:1", "1:db:0"} {
		if _, err := ParseForward(bad); err == nil {
			t.Errorf("%q はエラーになるべき", bad)
		}
	}
}

func TestParseDetailedForward(t *testing.T) {
	cases := []struct {
		local, remote string
		want          Forward
	}{
		{"15432", "db:5432", Forward{ForwardLocal, "127.0.0.1", 15432, "db", 5432}},
		{"0.0.0.0:8080", "localhost:80", Forward{ForwardLocal, "0.0.0.0", 8080, "localhost", 80}},
		{"[::1]:8080", "[fd00::1]:80", Forward{ForwardLocal, "::1", 8080, "fd00::1", 80}},
	}
	for _, c := range cases {
		got, err := parseDetailedForward("", c.local, c.remote)
		if err != nil || got != c.want {
			t.Errorf("parseDetailedForward(%q, %q) = %+v, %v", c.local, c.remote, got, err)
		}
	}
	if _, err := parseDetailedForward("", "", "db:1"); err == nil || !strings.Contains(err.Error(), "local") {
		t.Errorf("local が無ければエラー: %v", err)
	}
	if _, err := parseDetailedForward("", "1", "db"); err == nil || !strings.Contains(err.Error(), "remote") {
		t.Errorf("remote の形式エラー: %v", err)
	}
}

func TestLocalAddr(t *testing.T) {
	if got := (Forward{Bind: "::1", Port: 80}).LocalAddr(); got != "[::1]:80" {
		t.Errorf("LocalAddr = %q", got)
	}
}

func TestParseDetailedForwardTypes(t *testing.T) {
	cases := []struct {
		typ, local, remote string
		want               Forward
	}{
		{"local", "15432", "db:5432", Forward{ForwardLocal, "127.0.0.1", 15432, "db", 5432}},
		{"remote", "localhost:3000", "8080", Forward{ForwardRemote, "", 8080, "localhost", 3000}},
		{"remote", "localhost:3000", "0.0.0.0:8080", Forward{ForwardRemote, "0.0.0.0", 8080, "localhost", 3000}},
		{"dynamic", "1080", "", Forward{ForwardDynamic, "127.0.0.1", 1080, "", 0}},
		{"dynamic", "0.0.0.0:1080", "", Forward{ForwardDynamic, "0.0.0.0", 1080, "", 0}},
	}
	for _, c := range cases {
		got, err := parseDetailedForward(c.typ, c.local, c.remote)
		if err != nil || got != c.want {
			t.Errorf("parseDetailedForward(%q, %q, %q) = %+v, %v", c.typ, c.local, c.remote, got, err)
		}
	}
	bad := []struct{ typ, local, remote, word string }{
		{"dynamic", "1080", "db:1", "remote"},
		{"remote", "3000", "8080", "local"},
		{"remote", "localhost:3000", "", "remote"},
		{"socks", "1080", "", "type"},
		{"dynamic", "", "", "local"},
		{"remote", "localhost:99999", "8080", "1 to 65535"},
	}
	for _, c := range bad {
		if _, err := parseDetailedForward(c.typ, c.local, c.remote); err == nil || !strings.Contains(err.Error(), c.word) {
			t.Errorf("parseDetailedForward(%q, %q, %q) は %q を含むエラーになるべき: %v", c.typ, c.local, c.remote, c.word, err)
		}
	}
}

func TestParseDetailedForwardRemoteKeyName(t *testing.T) {
	_, err := parseDetailedForward("remote", "localhost:3000", "a:b:c")
	if err == nil || !strings.Contains(err.Error(), "remote") || strings.Contains(err.Error(), "local must") {
		t.Errorf("remote の待ち受けエラーは remote を名指しするべき: %v", err)
	}
}

func TestParseDetailedForwardRemoteLocalKeyName(t *testing.T) {
	_, err := parseDetailedForward("remote", "3000", "8080")
	if err == nil || !strings.Contains(err.Error(), "local must") || strings.Contains(err.Error(), "remote must") {
		t.Errorf("remote の local の書式エラーは local を名指しするべき: %v", err)
	}
}

func TestListensLocally(t *testing.T) {
	for typ, want := range map[ForwardType]bool{ForwardLocal: true, ForwardDynamic: true, ForwardRemote: false} {
		if got := (Forward{Type: typ}).ListensLocally(); got != want {
			t.Errorf("%s の ListensLocally = %v", typ, got)
		}
	}
}
