// Package supervisor は子プロセスを起動・監視し、終了したら張り直す。
package supervisor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/kukv/hashigo/internal/driver"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
)

// ErrAllExited は、停止の指示が無いまま全スロットが failed になったことを表す。
var ErrAllExited error = &msgError{id: "supervisor.all_exited"}

// msgError は表示する時点で訳すエラー。errors.Is はポインタの同一性で比べる。
type msgError struct{ id string }

func (e *msgError) Error() string { return i18n.T(e.id) }

const (
	minBackoff  = time.Second
	maxBackoff  = 60 * time.Second
	stableAfter = 60 * time.Second // これだけ動いたら、次のバックオフを 1s に戻す
)

// Unit は監視する1トンネル。
type Unit struct {
	ID        string
	Env       string // 状態ファイルと status の表示用
	Protected bool
	Reconnect bool // false なら、終了したスロットを再接続せずに failed にする
	Driver    driver.Driver
}

// Clock は時刻と待ち合わせ。テストで差し替える。
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Supervisor はトンネルのプロセスを起動し、停止の指示まで監視する。
// スロット（Driver.Preview の1要素）ごとに、終了したら指数バックオフで張り直す。
type Supervisor struct {
	Out            io.Writer     // 状態の変化と子プロセスの出力を書く先
	StopTimeout    time.Duration // SIGTERM から SIGKILL までの猶予。0 なら 5 秒
	Clock          Clock         // nil なら実時間
	HealthInterval time.Duration // ヘルスチェックの間隔。0 なら 10 秒
	HealthTimeout  time.Duration // ヘルスチェックの接続のタイムアウト。0 なら 2 秒
	State          *state.File   // nil なら状態ファイルを書かない
	Base           state.Run     // 状態ファイルの pid / started_at / config

	out      *syncWriter
	mu       sync.Mutex // slots の差し替えを守る（Run の途中で Slots が呼ばれてもよい）
	slots    []*slot
	writeMu  sync.Mutex
	warnOnce sync.Once
}

type slot struct {
	unit  Unit
	index int // Prepare が返すスライスでの位置
	label string
	mu    sync.Mutex
	st    state.Slot
}

func (s *Supervisor) clock() Clock {
	if s.Clock == nil {
		return realClock{}
	}
	return s.Clock
}

// Run は全ユニットのスロットを起動する。ctx がキャンセルされたら全停止して nil を返す。
// 停止の指示が無いまま全スロットが failed になったら ErrAllExited を返す。
func (s *Supervisor) Run(ctx context.Context, units []Unit) error {
	s.out = &syncWriter{w: s.Out}
	var slots []*slot
	for _, u := range units {
		for i, sp := range u.Driver.Preview() {
			slots = append(slots, &slot{unit: u, index: i, label: "[" + u.ID + "] ", st: state.Slot{
				Tunnel: u.ID, Env: u.Env, Protected: u.Protected, Ports: portStrings(sp.Ports), RemotePorts: remoteStrings(sp.Remote), State: state.Starting,
			}})
		}
	}
	s.mu.Lock()
	s.slots = slots
	s.mu.Unlock()
	s.changed()
	var wg sync.WaitGroup
	for _, sl := range slots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.runSlot(ctx, sl)
		}()
	}
	wg.Wait()
	if s.State != nil {
		if err := s.State.Remove(); err != nil {
			s.out.printf("%s\n", i18n.Tf("supervisor.state_remove_failed", map[string]any{"Err": err}))
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return ErrAllExited
}

// Slots は各スロットの現在の状態を返す。Run がスロットを作る前は空。
func (s *Supervisor) Slots() []state.Slot {
	s.mu.Lock()
	slots := s.slots
	s.mu.Unlock()
	out := make([]state.Slot, len(slots))
	for i, sl := range slots {
		sl.mu.Lock()
		out[i] = sl.st
		out[i].Ports = append([]string(nil), sl.st.Ports...)
		out[i].RemotePorts = append([]string(nil), sl.st.RemotePorts...)
		sl.mu.Unlock()
	}
	return out
}

func (s *Supervisor) update(sl *slot, fn func(*state.Slot)) {
	sl.mu.Lock()
	fn(&sl.st)
	sl.mu.Unlock()
	s.changed()
}

// changed は状態が変わったときに呼び、状態ファイルを書き直す。
// 古いスナップショットが新しいものを上書きしないよう、取得から書き込みまでを1つのロックで囲む。
func (s *Supervisor) changed() {
	if s.State == nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	r := s.Base
	r.Slots = s.Slots()
	if err := s.State.Write(r); err != nil {
		s.warnOnce.Do(func() { s.out.printf("%s\n", i18n.Tf("supervisor.state_write_failed", map[string]any{"Err": err})) })
	}
}

func (s *Supervisor) runSlot(ctx context.Context, sl *slot) {
	clk := s.clock()
	delay := minBackoff
	for {
		var ranFor time.Duration
		var lastErr string
		sp, err := s.prepare(ctx, sl)
		if err != nil {
			if ctx.Err() != nil {
				s.stopped(sl)
				return
			}
			s.out.printf("%s%s\n", sl.label, i18n.Tf("supervisor.prepare_failed", map[string]any{"Err": err}))
			lastErr = err.Error()
		} else {
			started := clk.Now()
			res := s.runOnce(ctx, sl, sp)
			ranFor = clk.Now().Sub(started)
			switch {
			case res.stopped:
				s.stopped(sl)
				return
			case res.startErr != nil:
				s.fail(sl, i18n.Tf("supervisor.start_failed", map[string]any{"Err": res.startErr}))
				return
			}
			if ctx.Err() != nil {
				s.stopped(sl)
				return
			}
			lastErr = exitText(res.err)
		}
		s.update(sl, func(st *state.Slot) { st.LastError = lastErr })

		if !sl.unit.Reconnect {
			s.fail(sl, i18n.T("supervisor.no_reconnect"))
			return
		}
		if ranFor >= stableAfter {
			delay = minBackoff
		}
		next := clk.Now().Add(delay)
		s.update(sl, func(st *state.Slot) {
			st.State, st.NextRetryAt, st.ChildPID, st.Healthy = state.Backoff, &next, 0, false
		})
		s.out.printf("%s%s\n", sl.label, i18n.Tf("supervisor.reconnecting", map[string]any{"Seconds": int(delay / time.Second)}))
		select {
		case <-ctx.Done():
			s.stopped(sl)
			return
		case <-clk.After(delay):
		}
		if ctx.Err() != nil {
			s.stopped(sl)
			return
		}
		s.update(sl, func(st *state.Slot) {
			st.State, st.NextRetryAt = state.Starting, nil
			st.Reconnects++
		})
		delay = min(delay*2, maxBackoff)
	}
}

func (s *Supervisor) stopped(sl *slot) {
	s.update(sl, func(st *state.Slot) {
		st.State, st.ChildPID, st.NextRetryAt, st.Healthy = state.Stopped, 0, nil, false
	})
	s.out.printf("%s%s\n", sl.label, i18n.T("supervisor.stopped"))
}

func (s *Supervisor) fail(sl *slot, reason string) {
	s.update(sl, func(st *state.Slot) {
		st.State, st.LastError, st.ChildPID, st.NextRetryAt, st.Healthy = state.Failed, reason, 0, nil, false
	})
	s.out.printf("%sfailed: %s\n", sl.label, reason)
}

// prepare は Driver.Prepare を呼び、このスロットの位置の Spec を返す。
func (s *Supervisor) prepare(ctx context.Context, sl *slot) (driver.ProcessSpec, error) {
	specs, err := sl.unit.Driver.Prepare(ctx)
	if err != nil {
		return driver.ProcessSpec{}, err
	}
	if sl.index >= len(specs) {
		return driver.ProcessSpec{}, errors.New(i18n.Tf("supervisor.process_count_changed", map[string]any{"N": sl.index + 1}))
	}
	sp := specs[sl.index]
	s.update(sl, func(st *state.Slot) { st.Ports, st.RemotePorts = portStrings(sp.Ports), remoteStrings(sp.Remote) })
	return sp, nil
}

type runResult struct {
	err      error // プロセスの終了理由
	stopped  bool  // ctx のキャンセルで止めた
	startErr error // 起動できなかった
}

// runOnce はプロセスを1回起動し、終了するか ctx がキャンセルされるまで待つ。
func (s *Supervisor) runOnce(ctx context.Context, sl *slot, sp driver.ProcessSpec) runResult {
	lw := &lineWriter{out: s.out, label: sl.label}
	cmd := exec.Command(sp.Path, sp.Args...)
	cmd.Env = append(os.Environ(), sp.Env...)
	cmd.Stdout, cmd.Stderr = lw, lw
	cmd.WaitDelay = 2 * time.Second

	child, err := platform.StartChild(cmd)
	if err != nil {
		s.out.printf("%s%s\n", sl.label, i18n.Tf("supervisor.start_failed", map[string]any{"Err": err}))
		return runResult{startErr: err}
	}
	defer child.Close()
	s.out.printf("%s%s\n", sl.label, i18n.Tf("supervisor.started", map[string]any{"PID": child.Process.Pid}))
	s.update(sl, func(st *state.Slot) { st.ChildPID, st.State = child.Process.Pid, state.Starting })

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	hctx, stopHealth := context.WithCancel(ctx)
	healthDone := make(chan struct{})
	// health が Run の戻りや状態ファイルの削除より後に書かないよう、終わりを待つ
	defer func() { stopHealth(); <-healthDone }()
	go func() { defer close(healthDone); s.health(hctx, sl, sp) }()
	select {
	case err := <-done:
		lw.flush()
		s.out.printf("%s%s\n", sl.label, i18n.Tf("supervisor.exited", map[string]any{"Reason": exitText(err)}))
		return runResult{err: err}
	case <-ctx.Done():
		s.stop(child, done)
		lw.flush()
		return runResult{stopped: true}
	}
}

func (s *Supervisor) stop(child *platform.Child, done <-chan error) {
	_ = child.Terminate()
	timeout := s.StopTimeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	select {
	case <-done: //nolint:errcheck // 止めた子の終了を待つだけで、終了理由は使わない
		return
	case <-time.After(timeout):
	}
	_ = child.Kill()
	<-done //nolint:errcheck // kill 後の終了を待つだけで、終了理由は見ない
}

// health はプロセスが動いている間、ローカルポートへの接続を定期的に確かめる。失敗しても kill しない。
func (s *Supervisor) health(ctx context.Context, sl *slot, sp driver.ProcessSpec) {
	interval := s.HealthInterval
	if interval == 0 {
		interval = 10 * time.Second
	}
	timeout := s.HealthTimeout
	if timeout == 0 {
		timeout = 2 * time.Second
	}
	wait := min(time.Second, interval)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = interval
		bad := unreachable(ctx, sp.Ports, timeout)
		if ctx.Err() != nil {
			return
		}
		now := s.clock().Now()
		var prev, cur string
		s.update(sl, func(st *state.Slot) {
			prev = st.State
			switch st.State {
			case state.Starting, state.Up, state.Unhealthy:
			default:
				cur = st.State
				return
			}
			st.Healthy, st.CheckedAt = bad == "", &now
			st.State = state.Up
			if bad != "" {
				st.State = state.Unhealthy
			}
			cur = st.State
		})
		switch {
		case cur == state.Up && prev == state.Starting && len(sp.Ports) > 0:
			s.out.printf("%s%s\n", sl.label, i18n.T("supervisor.connected"))
		case cur == state.Up && prev == state.Unhealthy:
			s.out.printf("%s%s\n", sl.label, i18n.T("supervisor.recovered"))
		case cur == state.Unhealthy && prev != state.Unhealthy:
			s.out.printf("%sunhealthy: %s\n", sl.label, i18n.Tf("supervisor.unhealthy", map[string]any{"Addr": bad}))
		}
	}
}

// unreachable は接続できなかった最初のアドレスを返す。全部つながれば "" を返す。
func unreachable(ctx context.Context, ports []driver.Listen, timeout time.Duration) string {
	d := net.Dialer{Timeout: timeout}
	for _, l := range ports {
		c, err := d.DialContext(ctx, "tcp", l.DialAddr())
		if err != nil {
			return l.String()
		}
		_ = c.Close()
	}
	return ""
}

func portStrings(ls []driver.Listen) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.String()
	}
	return out
}

func remoteStrings(ls []driver.Listen) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.RemoteString())
	}
	return out
}

func exitText(err error) string {
	if err == nil {
		return i18n.T("supervisor.exit_code_zero")
	}
	return err.Error()
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) printf(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = fmt.Fprintf(s.w, format, args...)
}

// lineWriter は子プロセスの出力を行ごとに区切り、接頭辞を付けて書く。
type lineWriter struct {
	out   *syncWriter
	label string
	mu    sync.Mutex
	buf   []byte
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			break
		}
		l.out.printf("%s%s\n", l.label, strings.TrimRight(string(l.buf[:i]), "\r"))
		l.buf = l.buf[i+1:]
	}
	return len(p), nil
}

func (l *lineWriter) flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buf) > 0 {
		l.out.printf("%s%s\n", l.label, strings.TrimRight(string(l.buf), "\r"))
		l.buf = nil
	}
}
