package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
	"github.com/kukv/hashigo/internal/testutil"
)

// realHost は、状態ファイルとログをテストごとの一時ディレクトリに置く、本物の Host。
// up -d の子（別プロセス）も同じ環境変数で同じ場所を使う。
func realHost(t *testing.T) *platform.Host {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
	return platform.Detect()
}

func runHost(h *platform.Host, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	d := Deps{Host: h, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, IsTTY: func() bool { return false }}
	code := Run(context.Background(), d, args)
	return code, out.String(), errOut.String()
}

func TestUpDetachedLogsDown(t *testing.T) {
	t.Setenv(cliMainEnv, "1")
	h := realHost(t)
	stateDir, _ := h.StateDir()
	t.Cleanup(func() {
		// 失敗したテストがポートを持った up を残さないようにする
		runs, _ := state.List(stateDir, runAlive)
		for _, r := range runs {
			_ = stopRun(r, stateDir)
		}
	})
	port := testutil.FreePort(t)
	p := writeConfig(t, upYAML(port, true))

	code, out, errOut := runHost(h, "up", "-d", "--yes", "--config", p, "prod")
	if code != 0 || !strings.Contains(out, "Started in the background") {
		t.Fatalf("up -d: code=%d out=%s err=%s", code, out, errOut)
	}
	testutil.WaitPort(t, port, 5*time.Second)
	runs, _ := state.List(stateDir, runAlive)
	if len(runs) != 1 || runs[0].Log == "" || runs[0].PID == os.Getpid() {
		t.Fatalf("別プロセスの up の状態ファイルにログの場所が書かれる: %+v", runs)
	}

	testutil.Eventually(t, 5*time.Second, func() bool {
		_, out, _ := runHost(h, "logs", "--config", p, "prod.db")
		return strings.Contains(out, "[prod.db] started")
	}, "logs に up の出力が出ない")

	code, out, errOut = runHost(h, "down")
	if code != 0 || !strings.Contains(out, "Stopped (pid") || !strings.Contains(out, "prod.db") {
		t.Fatalf("down: code=%d out=%s err=%s", code, out, errOut)
	}
	// Windows では ssh.exe が Job Object のハンドルが閉じてから終わるので、少し遅れることがある
	testutil.Eventually(t, 5*time.Second, func() bool { return !testutil.PortOpen(port) }, "down のあとはポートが閉じる")
	if entries, _ := os.ReadDir(stateDir); len(entries) != 0 {
		t.Errorf("down のあとに状態ファイルが残っている: %v", entries)
	}
	if b, _ := os.ReadFile(runs[0].Log); len(b) == 0 {
		t.Error("down のあともログは残す")
	}
	if code, _, errOut := runHost(h, "down"); code != 1 || !strings.Contains(errOut, "no background up to stop") {
		t.Errorf("止めるものが無ければエラー: code=%d %s", code, errOut)
	}
}

func TestDownAndLogsIgnoreForegroundUp(t *testing.T) {
	h := testHost(t)
	dir, _ := h.StateDir()
	st, err := platform.StartTime(os.Getpid())
	if err != nil {
		t.Skip("この OS ではプロセスの起動時刻を取れない")
	}
	// フォアグラウンドの up（Log が空）は down / logs の対象にしない
	if err := state.New(dir, os.Getpid()).Write(state.Run{PID: os.Getpid(), StartedAt: st, Slots: []state.Slot{{Tunnel: "prod.db"}}}); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runWith(t, h, "down"); code != 1 || !strings.Contains(errOut, "no background up to stop") {
		t.Errorf("down: code=%d %s", code, errOut)
	}
	if code, _, errOut := runWith(t, h, "logs"); code != 1 || !strings.Contains(errOut, "no background up is running") {
		t.Errorf("logs: code=%d %s", code, errOut)
	}
}

func TestDetachedRunsFiltersByTunnel(t *testing.T) {
	h := testHost(t)
	dir, _ := h.StateDir()
	st, err := platform.StartTime(os.Getpid())
	if err != nil {
		t.Skip("この OS ではプロセスの起動時刻を取れない")
	}
	if err := state.New(dir, os.Getpid()).Write(state.Run{PID: os.Getpid(), StartedAt: st, Log: "x.log", Slots: []state.Slot{{Tunnel: "prod.db"}}}); err != nil {
		t.Fatal(err)
	}
	p := writeConfig(t, `
environments:
  prod:
    tunnels:
      db: { host: a, forwards: ["15432:db:5432"] }
      web: { host: a, forwards: ["18080:web:80"] }
`)
	a := &app{d: Deps{Host: h}, configPath: p}
	if runs, err := a.detachedRuns([]string{"prod.web"}); err != nil || len(runs) != 0 {
		t.Errorf("prod.web を含まない up は選ばない: %v %v", runs, err)
	}
	if runs, err := a.detachedRuns([]string{"prod"}); err != nil || len(runs) != 1 {
		t.Errorf("prod.db を含む up を選ぶ: %v %v", runs, err)
	}
	if runs, err := a.detachedRuns(nil); err != nil || len(runs) != 1 {
		t.Errorf("対象なしなら全部: %v %v", runs, err)
	}
}

func TestRemoveOldLogs(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-8 * 24 * time.Hour)
	write := func(name string, mod time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stale := write("1.log", old)
	live := write("2.log", old)
	recent := write("3.log", now)
	other := write("note.txt", old)
	removeOldLogs(dir, []state.Run{{Log: live}}, now)
	for p, want := range map[string]bool{stale: false, live: true, recent: true, other: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s が残っているか = %v、期待 %v", filepath.Base(p), err == nil, want)
		}
	}
}

func TestShowLogsFollow(t *testing.T) {
	p := filepath.Join(t.TempDir(), "1.log")
	if err := os.WriteFile(p, []byte("a\nb"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out testutil.SyncBuffer
	var alive atomic.Bool
	alive.Store(true)
	done := make(chan error, 1)
	go func() {
		done <- showLogs(context.Background(), &out, []state.Run{{PID: 1, Log: p}}, true, func(state.Run) bool { return alive.Load() })
	}()
	testutil.Eventually(t, 5*time.Second, func() bool { return out.String() == "a\n" }, "改行までを先に書く")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(f, "c\nd")
	_ = f.Close()
	testutil.Eventually(t, 5*time.Second, func() bool { return out.String() == "a\nbc\n" }, "追記を追いかける")
	alive.Store(false)
	select {
	case err := <-done:
		if err != nil || out.String() != "a\nbc\nd" {
			t.Errorf("up が終わったら残りを書いて終える: %v %q", err, out.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("up が終わっても logs -f が終わらない")
	}
}

// up -d の子は、設定ファイルの language で、ログに書くエラーの言語を決める。
func TestDaemonChildUsesConfigLanguage(t *testing.T) {
	h := realHost(t)
	logDir, _ := h.LogDir()
	p := writeConfig(t, "language: ja\n"+fmt.Sprintf("defaults:\n  ssh: %q\nenvironments:\n  prod:\n    tunnels:\n      db:\n        host: example\n        forwards: [\"%d:db:5432\"]\n",
		filepath.Join(t.TempDir(), "no-such-ssh"), testutil.FreePort(t)))

	cmd := exec.Command(os.Args[0], "up", "--config", p, "--yes", "--"+daemonChildFlag, "--", "prod")
	cmd.Env = append(os.Environ(), cliMainEnv+"=1")
	if err := cmd.Run(); err == nil {
		t.Fatal("存在しない ssh なら子はエラーで終わる")
	}
	b, err := os.ReadFile(filepath.Join(logDir, strconv.Itoa(cmd.ProcessState.Pid())+".log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "エラー:") {
		t.Errorf("ログ = %q, want 日本語のエラーで始まる", b)
	}
}
