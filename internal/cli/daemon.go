package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
)

// daemonChildFlag は up -d が起動する子に付ける隠しフラグ。
const daemonChildFlag = "daemon-child"

const (
	startWait   = 10 * time.Second   // up -d が子の起動を待つ時間
	stopWait    = 15 * time.Second   // down が up の終了を待つ時間。スーパーバイザの StopTimeout（5 秒）より長くする
	logMaxAge   = 7 * 24 * time.Hour // これより古い停止済みのログは up -d のときに消す
	pollEvery   = 200 * time.Millisecond
	followEvery = 500 * time.Millisecond
)

// upDetached は起動前のチェックをこのプロセスで済ませてから、自分自身を up の子として再実行する。
// 子の状態ファイルができたら戻る。子がすぐ終わったら、ログの中身を表示してエラーにする。
func (a *app) upDetached(c *cobra.Command, args []string, yes bool) error {
	path, _, err := a.prepareUp(args, yes)
	if err != nil {
		return err
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	stateDir, err := a.d.Host.StateDir()
	if err != nil {
		return err
	}
	logDir, err := a.d.Host.LogDir()
	if err != nil {
		return err
	}
	removeOldLogs(logDir, a.liveRuns(), time.Now())
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("cli.daemon.exe_not_found"), err)
	}
	// protected の確認はここで済ませたので、子には --yes を渡す
	cmd := exec.Command(exe, append([]string{"up", "--config", path, "--yes", "--" + daemonChildFlag, "--"}, args...)...)
	if err := platform.StartDetached(cmd); err != nil {
		return fmt.Errorf("%s: %w", i18n.T("cli.daemon.start_failed"), err)
	}
	pid := cmd.Process.Pid
	logPath := daemonLogPath(logDir, pid)
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	deadline := time.After(startWait)
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		if _, err := os.Stat(filepath.Join(stateDir, strconv.Itoa(pid)+".json")); err == nil {
			_, _ = fmt.Fprintln(c.OutOrStdout(), i18n.Tf("cli.daemon.started", map[string]any{"PID": pid, "Log": logPath}))
			return nil
		}
		select {
		case <-exited:
			b, _ := os.ReadFile(logPath)
			_, _ = c.ErrOrStderr().Write(b)
			return errors.New(i18n.Tf("cli.daemon.exited_early", map[string]any{"Log": logPath}))
		case <-deadline:
			return errors.New(i18n.Tf("cli.daemon.start_unconfirmed", map[string]any{"PID": pid, "Log": logPath}))
		case <-tick.C:
		}
	}
}

func daemonLogPath(dir string, pid int) string {
	return filepath.Join(dir, strconv.Itoa(pid)+".log")
}

// openDaemonLog は up -d の子として、自分の pid のログファイルを開き、以降の出力をそこへ向ける。
func (a *app) openDaemonLog(c *cobra.Command) error {
	dir, err := a.d.Host.LogDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	p := daemonLogPath(dir, os.Getpid())
	// 同じ名前のログは pid が再利用される前の、終了した up のものなので中身を捨てる
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	// プロセスが終わるまで書き続けるので閉じない
	a.logPath = p
	a.d.Stdout, a.d.Stderr = f, f
	c.Root().SetOut(f)
	c.Root().SetErr(f)
	return nil
}

// removeOldLogs は、動いている up のもの以外で、最後の書き込みから logMaxAge を過ぎたログを消す。
func removeOldLogs(dir string, live []state.Run, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	inUse := map[string]bool{}
	for _, r := range live {
		inUse[filepath.Clean(r.Log)] = true
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil || inUse[p] || now.Sub(info.ModTime()) < logMaxAge {
			continue
		}
		_ = os.Remove(p)
	}
}

// detachedRuns は up -d で起動した、動いている up を返す。対象を指定したら、そのトンネルを含むものに絞る。
func (a *app) detachedRuns(args []string) ([]state.Run, error) {
	var ids map[string]bool
	if len(args) > 0 {
		cfg, _, err := a.load()
		if err != nil {
			return nil, err
		}
		tunnels, err := cfg.Select(args)
		if err != nil {
			return nil, err
		}
		ids = map[string]bool{}
		for _, t := range tunnels {
			ids[t.ID()] = true
		}
	} else if p, err := config.Find(a.configPath, a.d.Host); err == nil {
		// 設定ファイルが無くても down / logs は動くので、見つかったときだけ言語を決める。
		a.applyLanguage(p)
	}
	var out []state.Run
	for _, r := range a.liveRuns() {
		if r.Log == "" {
			continue
		}
		if ids == nil || slices.ContainsFunc(r.Slots, func(s state.Slot) bool { return ids[s.Tunnel] }) {
			out = append(out, r)
		}
	}
	return out, nil
}

// runTunnels は up が動かしているトンネルを、重複を除いて並べる。
func runTunnels(r state.Run) string {
	var ids []string
	for _, s := range r.Slots {
		if !slices.Contains(ids, s.Tunnel) {
			ids = append(ids, s.Tunnel)
		}
	}
	return strings.Join(ids, ", ")
}

func (a *app) downCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "down [" + i18n.T("cli.arg.targets") + "]",
		Short:             i18n.T("cli.short.down"),
		ValidArgsFunction: a.completeTargets,
		RunE: func(c *cobra.Command, args []string) error {
			runs, err := a.detachedRuns(args)
			if err != nil {
				return err
			}
			if len(runs) == 0 {
				return errors.New(i18n.T("cli.daemon.no_runs_to_stop"))
			}
			dir, err := a.d.Host.StateDir()
			if err != nil {
				return err
			}
			var failed []string
			for _, r := range runs {
				if err := stopRun(r, dir); err != nil {
					failed = append(failed, err.Error())
					continue
				}
				_, _ = fmt.Fprintln(c.OutOrStdout(), i18n.Tf("cli.daemon.stopped", map[string]any{"PID": r.PID, "Tunnels": runTunnels(r)}))
			}
			if len(failed) > 0 {
				return errors.New(strings.Join(failed, "\n"))
			}
			return nil
		},
	}
}

// stopRun は up を止め、終わるまで待つ。up が消せなかった状態ファイル（Windows では強制終了になる）は消す。
// 止まらなくても強制終了はしない。up だけを殺すと、別のプロセスグループの ssh がポートを持ったまま残る。
func stopRun(r state.Run, stateDir string) error {
	if err := platform.StopProcess(r.PID); err != nil && runAlive(r) {
		return fmt.Errorf("%s: %w", i18n.Tf("cli.daemon.stop_failed", map[string]any{"PID": r.PID}), err)
	}
	deadline := time.Now().Add(stopWait)
	for runAlive(r) {
		if time.Now().After(deadline) {
			return errors.New(i18n.Tf("cli.daemon.stop_timeout", map[string]any{"PID": r.PID, "Wait": stopWait.String()}))
		}
		time.Sleep(pollEvery)
	}
	return state.New(stateDir, r.PID).Remove()
}

func (a *app) logsCmd() *cobra.Command {
	var follow bool
	c := &cobra.Command{
		Use:               "logs [" + i18n.T("cli.arg.targets") + "]",
		Short:             i18n.T("cli.short.logs"),
		ValidArgsFunction: a.completeTargets,
		RunE: func(c *cobra.Command, args []string) error {
			runs, err := a.detachedRuns(args)
			if err != nil {
				return err
			}
			if len(runs) == 0 {
				dir, _ := a.d.Host.LogDir()
				return errors.New(i18n.Tf("cli.daemon.no_live_runs", map[string]any{"Dir": dir}))
			}
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return showLogs(ctx, c.OutOrStdout(), runs, follow, runAlive)
		},
	}
	c.Flags().BoolVarP(&follow, "follow", "f", false, i18n.T("cli.flag.follow"))
	return c
}

type logTail struct {
	run    state.Run
	offset int64
	done   bool
}

// showLogs はログを表示する。follow なら、全部の up が終わるか ctx が終わるまで追いかける。
// 複数の up を追いかけるときに行が混ざらないよう、改行までを1単位として書く。
func showLogs(ctx context.Context, w io.Writer, runs []state.Run, follow bool, alive func(state.Run) bool) error {
	tails := make([]*logTail, len(runs))
	for i, r := range runs {
		tails[i] = &logTail{run: r}
		if len(runs) > 1 && !follow {
			_, _ = fmt.Fprintf(w, "==> pid %d: %s（%s）<==\n", r.PID, runTunnels(r), r.Log)
		}
		if err := tails[i].copy(w, !follow); err != nil {
			return err
		}
	}
	if !follow {
		return nil
	}
	tick := time.NewTicker(followEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		left := 0
		for _, t := range tails {
			if t.done {
				continue
			}
			// 先に生死を見てから読む。終わっていたら、最後まで書き出して終える
			t.done = !alive(t.run)
			if err := t.copy(w, t.done); err != nil {
				return err
			}
			if !t.done {
				left++
			}
		}
		if left == 0 {
			return nil
		}
	}
}

// copy は前回の続きからログを書く。all でなければ、最後の改行より後ろは次回に回す。
func (t *logTail) copy(w io.Writer, all bool) error {
	f, err := os.Open(t.run.Log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if !all {
		b = b[:bytes.LastIndexByte(b, '\n')+1]
	}
	t.offset += int64(len(b))
	_, err = w.Write(b)
	return err
}
