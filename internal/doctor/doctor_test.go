package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/language"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
)

// fakeRunner は「コマンド 引数...」をキーに出力を返す。値が ERR: で始まればその文言のエラーにする。
type fakeRunner map[string]string

func (f fakeRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	out, ok := f[key]
	if !ok {
		return nil, fmt.Errorf("想定外の呼び出し: %s", key)
	}
	if msg, isErr := strings.CutPrefix(out, "ERR:"); isErr {
		return nil, errors.New(msg)
	}
	return []byte(out), nil
}

func newHost(files, paths map[string]string, run fakeRunner) *platform.Host {
	return &platform.Host{
		GOOS:   "linux",
		Getenv: func(string) string { return "" },
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := files[p]; ok {
				return []byte(s), nil
			}
			return nil, fs.ErrNotExist
		},
		LookPath: func(name string) (string, error) {
			if p, ok := paths[name]; ok {
				return p, nil
			}
			return "", exec.ErrNotFound
		},
		Stat: func(p string) (fs.FileInfo, error) {
			if _, ok := files[p]; ok {
				return nil, nil
			}
			return nil, fs.ErrNotExist
		},
		HomeDir: func() (string, error) { return "/home/u", nil },
		Run:     run,
	}
}

func loadConfig(t *testing.T, yaml string) *config.Config {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hashigo.yaml")
	if err := os.WriteFile(p, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func runDoctor(h *platform.Host, cfg *config.Config, runs []state.Run, dial func(string) bool) []Result {
	return Run(context.Background(), Env{Host: h, Config: cfg, Tunnels: cfg.Tunnels(), Runs: runs, Dial: dial})
}

func find(t *testing.T, rs []Result, title string) Result {
	t.Helper()
	for _, r := range rs {
		if r.Title == title {
			return r
		}
	}
	t.Fatalf("項目 %q が無い", title)
	return Result{}
}

func hasLine(r Result, sub string) bool {
	for _, l := range r.Lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func closed(string) bool { return false }

const sshYAML = "tunnels:\n  db: { host: ap, forwards: [\"15432:db:5432\"] }\n"

func TestPrint(t *testing.T) {
	var out bytes.Buffer
	rs := []Result{
		{Level: OK, Title: "a", Lines: []string{"x"}},
		{Level: Warn, Title: "b"},
		{Level: Fail, Title: "c"},
		{Level: NA, Title: "d"},
	}
	Print(&out, rs)
	want := "✓ a\n    x\n⚠ b\n✗ c\n- d: n/a\n"
	if out.String() != want {
		t.Errorf("Print =\n%s\nwant\n%s", out.String(), want)
	}
	if !HasFail(rs) || HasFail(rs[:2]) {
		t.Error("HasFail は ✗ があるときだけ true")
	}
}

func TestPrintJapanese(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })
	i18n.SetLanguage(language.Japanese)
	var out bytes.Buffer
	Print(&out, []Result{na("ssh")})
	if want := "- ssh: 対象外\n"; out.String() != want {
		t.Errorf("Print = %q, want %q", out.String(), want)
	}
}

func TestLinuxSSHOnly(t *testing.T) {
	h := newHost(nil, map[string]string{"ssh": "/usr/bin/ssh"}, fakeRunner{
		"/usr/bin/ssh -V": "OpenSSH_9.6p1, OpenSSL 3.0.13\n",
	})
	rs := runDoctor(h, loadConfig(t, sshYAML), nil, closed)
	if r := find(t, rs, "runtime environment"); r.Level != OK || !hasLine(r, "OS: linux") {
		t.Errorf("実行環境 = %+v", r)
	}
	if r := find(t, rs, "ssh"); r.Level != OK || !hasLine(r, "/usr/bin/ssh: OpenSSH_9.6p1") {
		t.Errorf("ssh = %+v", r)
	}
	if r := find(t, rs, "local port conflicts"); r.Level != OK || !hasLine(r, "no conflicts") {
		t.Errorf("ポート = %+v", r)
	}
	if r := find(t, rs, "ssh config"); r.Level != OK || !hasLine(r, "ssh (/usr/bin/ssh, ssh_config: auto)") {
		t.Errorf("config = %+v", r)
	}
	if HasFail(rs) {
		t.Errorf("✗ は無い: %+v", rs)
	}
}

func TestPortsOwner(t *testing.T) {
	h := newHost(nil, map[string]string{"ssh": "/usr/bin/ssh"}, fakeRunner{"/usr/bin/ssh -V": "OpenSSH_9\n"})
	cfg := loadConfig(t, "tunnels:\n  a: { host: x, forwards: [\"15432:db:5432\"] }\n  b: { host: y, forwards: [\"16379:r:6379\"] }\n")
	runs := []state.Run{{PID: 7, Slots: []state.Slot{{Tunnel: "dev.db", Ports: []string{"127.0.0.1:15432"}}}}}
	r := find(t, runDoctor(h, cfg, runs, func(string) bool { return true }), "local port conflicts")
	if r.Level != Warn || !hasLine(r, "dev.db (up of pid 7) is in use") || !hasLine(r, "127.0.0.1:16379 (b): in use by a process outside hashigo") {
		t.Errorf("ポート = %+v", r)
	}
}

func TestPortsSkipsRemote(t *testing.T) {
	h := newHost(nil, map[string]string{"ssh": "/usr/bin/ssh"}, fakeRunner{"/usr/bin/ssh -V": "OpenSSH_9\n"})
	cfg := loadConfig(t, "tunnels:\n  rt: { host: x, forwards: [{ type: remote, remote: 8080, local: \"localhost:3000\" }] }\n")
	r := find(t, runDoctor(h, cfg, nil, func(string) bool { return true }), "local port conflicts")
	if r.Level != OK || !hasLine(r, "no conflicts") {
		t.Errorf("remote だけなら衝突なし: %+v", r)
	}
}
