// Package doctor は、実行環境と設定が hashigo の前提を満たしているかを確かめる（仕様 9 の doctor）。
package doctor

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/state"
)

// Level は確認の結果。
type Level int

// 結果の種類。NA は「対象外」。
const (
	NA Level = iota
	OK
	Warn
	Fail
)

// Result は確認項目1つの結果。
type Result struct {
	Level Level
	Title string
	Lines []string
}

// line は詳細を1行足し、l が今の結果より悪ければ結果を l にする。
func (r *Result) line(l Level, id string, data map[string]any) {
	r.Lines = append(r.Lines, i18n.Tf(id, data))
	if l > r.Level {
		r.Level = l
	}
}

func ok(title string) Result { return Result{Level: OK, Title: title} }

func na(title string) Result { return Result{Level: NA, Title: title} }

// Env は確認に使う入力。
type Env struct {
	Host    *platform.Host
	Config  *config.Config
	Tunnels []*config.Tunnel // 確認の対象
	Runs    []state.Run      // 動いている up
	Dial    func(addr string) bool
}

type checker struct {
	ctx context.Context
	e   Env
}

// Run は確認項目を仕様の番号順に実行する。
func Run(ctx context.Context, e Env) []Result {
	c := &checker{ctx: ctx, e: e}
	return []Result{
		c.platform(),      // 1
		c.ssh(),           // 2
		c.ports(),         // 3
		c.configPaths(),   // 4
		c.identityFiles(), // 5
		c.hosts(),         // 6
	}
}

var marks = map[Level]string{OK: "✓", Warn: "⚠", Fail: "✗"}

// Print は結果を1項目ずつ表示する。詳細は4字下げで続ける。
func Print(w io.Writer, rs []Result) {
	for _, r := range rs {
		if r.Level == NA {
			_, _ = fmt.Fprintf(w, "- %s: %s\n", r.Title, i18n.T("doctor.na"))
		} else {
			_, _ = fmt.Fprintf(w, "%s %s\n", marks[r.Level], r.Title)
		}
		for _, l := range r.Lines {
			_, _ = fmt.Fprintf(w, "    %s\n", l)
		}
	}
}

// HasFail は ✗ が1つでもあるかを返す。
func HasFail(rs []Result) bool {
	for _, r := range rs {
		if r.Level == Fail {
			return true
		}
	}
	return false
}

// version は bin arg を実行し、出力の1行目を返す。ssh -V は stderr に出すので stderr も取り込む。
func (c *checker) version(bin, arg string) (Level, string, map[string]any) {
	out, err := c.e.Host.Runner(platform.RunOptions{Combined: true}).Output(c.ctx, bin, arg)
	if err != nil {
		return Fail, "doctor.ssh_run_failed", map[string]any{"Bin": bin, "Arg": arg, "Err": platform.ErrText(err)}
	}
	return OK, "doctor.ssh_version", map[string]any{"Bin": bin, "Line": firstLine(out)}
}

func firstLine(b []byte) string {
	s := strings.ReplaceAll(string(b), "\r", "")
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
