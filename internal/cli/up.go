package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/driver"
	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
	"github.com/kukv/hashigo/internal/supervisor"
)

func (a *app) upCmd() *cobra.Command {
	var yes, detach, daemonChild bool
	c := &cobra.Command{
		Use:               "up <対象...>",
		Short:             "トンネルを起動する（Ctrl-C で全停止、-d でバックグラウンド）",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: a.completeTargets,
		RunE: func(c *cobra.Command, args []string) error {
			if detach {
				return a.upDetached(c, args, yes)
			}
			if daemonChild {
				if err := a.openDaemonLog(c); err != nil {
					return err
				}
			}
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer stop()
			return a.up(ctx, c, args, yes)
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "protected 環境の確認を省略する")
	c.Flags().BoolVarP(&detach, "detach", "d", false, "バックグラウンドで起動する（止めるのは down、出力は logs）")
	c.Flags().BoolVar(&daemonChild, daemonChildFlag, false, "up -d が起動した子として動く（内部用）")
	_ = c.Flags().MarkHidden(daemonChildFlag)
	return c
}

func (a *app) up(ctx context.Context, c *cobra.Command, args []string, yes bool) error {
	path, units, err := a.prepareUp(args, yes)
	if err != nil {
		return err
	}
	w := c.ErrOrStderr()
	sup := &supervisor.Supervisor{Out: w}
	a.attachState(w, sup, path)
	return sup.Run(ctx, units)
}

// prepareUp は設定を読み、起動前のチェック（protected の確認、ポートの使用）をしてユニットを組み立てる。
func (a *app) prepareUp(args []string, yes bool) (string, []supervisor.Unit, error) {
	cfg, path, err := a.load()
	if err != nil {
		return "", nil, err
	}
	tunnels, err := cfg.Select(args)
	if err != nil {
		return "", nil, err
	}
	if len(tunnels) == 0 {
		return "", nil, errors.New("起動するトンネルがありません")
	}
	built, err := a.buildUnits(cfg, tunnels)
	if err != nil {
		return "", nil, err
	}
	if err := a.confirmProtected(cfg, tunnels, yes); err != nil {
		return "", nil, err
	}
	if err := checkPorts(tunnels, a.liveRuns()); err != nil {
		return "", nil, err
	}
	units := make([]supervisor.Unit, len(built))
	for i, b := range built {
		units[i] = b.unit()
	}
	return path, units, nil
}

// confirmProtected は protected の環境を含むとき、起動してよいかを確認する。
func (a *app) confirmProtected(cfg *config.Config, tunnels []*config.Tunnel, yes bool) error {
	set := map[string]bool{}
	for _, t := range tunnels {
		if e := cfg.Envs[t.Env]; e != nil && e.Protected {
			set[t.Env] = true
		}
	}
	if len(set) == 0 || yes {
		return nil
	}
	var envs []string
	for e := range set {
		envs = append(envs, e)
	}
	sort.Strings(envs)
	names := strings.Join(envs, ", ")
	if !a.d.IsTTY() {
		return fmt.Errorf("%s は protected です。端末から実行して確認に答えるか、--yes を付けてください", names)
	}
	_, _ = fmt.Fprintf(a.d.Stderr, "%s は protected です。起動しますか? [y/N] ", names)
	line, _ := bufio.NewReader(a.d.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	}
	return errors.New("起動を取りやめました")
}

// runAlive は状態ファイルの up がまだ動いているかを返す。start_token があればそれで、無ければ started_at で比べる。
func runAlive(r state.Run) bool {
	if r.StartToken != "" {
		return platform.IsAliveToken(r.PID, r.StartToken)
	}
	return platform.IsAlive(r.PID, r.StartedAt)
}

// liveRuns は動いている up の状態ファイルを読む。残骸は削除される。読めなければ空として扱う。
func (a *app) liveRuns() []state.Run {
	dir, err := a.d.Host.StateDir()
	if err != nil {
		return nil
	}
	runs, err := state.List(dir, runAlive)
	if err != nil {
		return nil
	}
	return runs
}

// dialOK は addr に TCP 接続できるかを返す。
func dialOK(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// checkPorts はローカルポートに接続を試し、使用中のものがあればエラーにする。
// 使っている相手は状態ファイルから特定し、特定できなければ hashigo 外のプロセスとする。
func checkPorts(tunnels []*config.Tunnel, runs []state.Run) error {
	var busy []string
	for _, t := range tunnels {
		for _, f := range t.Forwards {
			if !f.ListensLocally() {
				continue
			}
			l := driver.Listen{Addr: f.Bind, Port: f.Port}
			if !dialOK(l.DialAddr()) {
				continue
			}
			owner := "hashigo 外のプロセス"
			if r, s, ok := state.FindPort(runs, l.String()); ok {
				owner = fmt.Sprintf("%s（pid %d の up）", s.Tunnel, r.PID)
			}
			busy = append(busy, fmt.Sprintf("%s の %s → %s", t.ID(), l.String(), owner))
		}
	}
	if len(busy) == 0 {
		return nil
	}
	return fmt.Errorf("ローカルポートが使用中のため起動しません:\n  %s", strings.Join(busy, "\n  "))
}

// attachState は状態ファイルを用意する。started_at には、残骸の判定と同じ StartTime の値を書く（R6）。
func (a *app) attachState(w io.Writer, sup *supervisor.Supervisor, configPath string) {
	dir, err := a.d.Host.StateDir()
	if err != nil {
		_, _ = fmt.Fprintf(w, "警告: 状態ファイルを使えません: %v\n", err)
		return
	}
	pid := os.Getpid()
	started, err := platform.StartTime(pid)
	if err != nil {
		started = time.Now()
	}
	if abs, err := filepath.Abs(configPath); err == nil {
		configPath = abs
	}
	sup.State = state.New(dir, pid)
	token, _ := platform.StartToken(pid)
	sup.Base = state.Run{PID: pid, StartedAt: started, StartToken: token, Config: configPath, Log: a.logPath}
}
