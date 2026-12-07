package cli

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
	"github.com/kukv/hashigo/internal/testutil"
)

// upYAML は偽 ssh（テストバイナリ自身）を ssh として使う設定。
func upYAML(port int, protected bool) string {
	return fmt.Sprintf(`
defaults:
  ssh: %q
environments:
  prod:
    protected: %t
    tunnels:
      db:
        host: example
        forwards: ["%d:db:5432"]
`, os.Args[0], protected, port)
}

func startUp(t *testing.T, stdin string, tty bool, args ...string) (context.CancelFunc, <-chan int, *testutil.SyncBuffer) {
	t.Helper()
	return startUpHost(t, testHost(t), stdin, tty, args...)
}

func startUpHost(t *testing.T, h *platform.Host, stdin string, tty bool, args ...string) (context.CancelFunc, <-chan int, *testutil.SyncBuffer) {
	t.Helper()
	t.Setenv("HASHIGO_FAKE", "1")
	var stderr testutil.SyncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d := Deps{Host: h, Stdin: strings.NewReader(stdin), Stdout: io.Discard, Stderr: &stderr, IsTTY: func() bool { return tty }}
	done := make(chan int, 1)
	go func() { done <- Run(ctx, d, args) }()
	return cancel, done, &stderr
}

func waitCode(t *testing.T, done <-chan int) int {
	t.Helper()
	select {
	case c := <-done:
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("up が終わらない")
		return -1
	}
}

func TestUpRunsAndStops(t *testing.T) {
	port := testutil.FreePort(t)
	p := writeConfig(t, upYAML(port, false))
	cancel, done, stderr := startUp(t, "", false, "up", "--config", p, "prod")
	testutil.WaitPort(t, port, 5*time.Second)
	cancel()
	if code := waitCode(t, done); code != 0 {
		t.Fatalf("Ctrl-C で止めたら終了コード 0: %d\n%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "[prod.db] stopped") {
		t.Errorf("stderr = %s", stderr.String())
	}
}

func TestUpProtected(t *testing.T) {
	port := testutil.FreePort(t)
	p := writeConfig(t, upYAML(port, true))

	_, done, stderr := startUp(t, "", false, "up", "--config", p, "prod")
	if code := waitCode(t, done); code != 1 || !strings.Contains(stderr.String(), "--yes") {
		t.Fatalf("TTY でなければ --yes が必要: code=%d %s", code, stderr.String())
	}

	_, done, stderr = startUp(t, "n\n", true, "up", "--config", p, "prod")
	if code := waitCode(t, done); code != 1 || !strings.Contains(stderr.String(), "startup cancelled") {
		t.Fatalf("n で取りやめ: code=%d %s", code, stderr.String())
	}

	cancel, done, stderr := startUp(t, "y\n", true, "up", "--config", p, "prod")
	testutil.WaitPort(t, port, 5*time.Second)
	cancel()
	if code := waitCode(t, done); code != 0 {
		t.Fatalf("y で起動: code=%d %s", code, stderr.String())
	}

	cancel, done, _ = startUp(t, "", false, "up", "--config", p, "--yes", "prod")
	testutil.WaitPort(t, port, 5*time.Second)
	cancel()
	if code := waitCode(t, done); code != 0 {
		t.Fatalf("--yes で確認を省略: code=%d", code)
	}
}

func TestUpPortBusy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	p := writeConfig(t, upYAML(port, false))

	_, done, stderr := startUp(t, "", false, "up", "--config", p, "prod")
	if code := waitCode(t, done); code != 1 || !strings.Contains(stderr.String(), "in use") {
		t.Fatalf("使用中のポートがあれば起動しない: code=%d %s", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "started") {
		t.Error("何も起動してはいけない")
	}
	if !strings.Contains(stderr.String(), "a process outside hashigo") {
		t.Errorf("状態ファイルに無ければ hashigo 外のプロセス: %s", stderr.String())
	}
}

func TestUpWritesStateFile(t *testing.T) {
	port := testutil.FreePort(t)
	p := writeConfig(t, upYAML(port, false))
	h := testHost(t)
	dir, _ := h.StateDir()
	cancel, done, stderr := startUpHost(t, h, "", false, "up", "--config", p, "prod")
	testutil.WaitPort(t, port, 5*time.Second)
	testutil.Eventually(t, 5*time.Second, func() bool {
		runs, _ := state.List(dir, runAlive)
		return len(runs) == 1 && runs[0].PID == os.Getpid() && len(runs[0].Slots) == 1 && runs[0].Slots[0].Tunnel == "prod.db"
	}, "状態ファイルが書かれない")
	cancel()
	if code := waitCode(t, done); code != 0 {
		t.Fatalf("code=%d %s", code, stderr.String())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("終了後に状態ファイルが残っている: %v", entries)
	}
}

func TestUpPortOwner(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	h := testHost(t)
	dir, _ := h.StateDir()
	st, err := platform.StartTime(os.Getpid())
	if err != nil {
		t.Skip("この OS ではプロセスの起動時刻を取れない")
	}
	run := state.Run{PID: os.Getpid(), StartedAt: st, Slots: []state.Slot{{Tunnel: "other.db", Ports: []string{fmt.Sprintf("127.0.0.1:%d", port)}}}}
	if err := state.New(dir, os.Getpid()).Write(run); err != nil {
		t.Fatal(err)
	}
	_, done, stderr := startUpHost(t, h, "", false, "up", "--config", writeConfig(t, upYAML(port, false)), "prod")
	if code := waitCode(t, done); code != 1 {
		t.Fatalf("code=%d", code)
	}
	if want := fmt.Sprintf("other.db (up pid %d)", os.Getpid()); !strings.Contains(stderr.String(), want) {
		t.Errorf("衝突相手を状態ファイルから特定する: %s", stderr.String())
	}
}

func TestCheckPortsSkipsRemote(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	cfg := loadCfg(t, fmt.Sprintf("tunnels:\n  rt: { host: x, forwards: [{ type: remote, remote: %d, local: \"localhost:3000\" }] }\n", port))
	if err := checkPorts(cfg.Tunnels(), nil); err != nil {
		t.Errorf("remote の待ち受けは手元のポートの確認に含めない: %v", err)
	}
}
