// Package platform は OS の差分を引き受ける。
package platform

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kukv/hashigo/internal/i18n"
)

// Runner は外部コマンドを実行して標準出力を返す。
type Runner interface {
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

// RunOptions は外部コマンドの実行方法。
type RunOptions struct {
	Combined bool // stderr も出力に含める（ssh -V など）
}

// ExecRunner は os/exec で実際に実行する Runner。ゼロ値は stdout だけを返す。
type ExecRunner struct{ Opts RunOptions }

func (r ExecRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if r.Opts.Combined {
		return cmd.CombinedOutput()
	}
	return cmd.Output()
}

// ErrText は外部コマンドのエラーを表示用の文字列にする。stderr が取れていればその中身を返す。
func ErrText(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(bytes.TrimSpace(ee.Stderr)) > 0 {
		return strings.TrimSpace(strings.ReplaceAll(string(ee.Stderr), "\r", ""))
	}
	return err.Error()
}

// Host は実行環境への窓口。テストでは各関数を差し替える。
type Host struct {
	GOOS     string
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	LookPath func(string) (string, error)
	Stat     func(string) (fs.FileInfo, error)
	HomeDir  func() (string, error)
	Run      Runner
	RunWith  func(RunOptions) Runner // nil なら Run を使う
}

// Detect は実際の実行環境の Host を返す。
func Detect() *Host {
	return &Host{
		GOOS:     runtime.GOOS,
		Getenv:   os.Getenv,
		ReadFile: os.ReadFile,
		LookPath: exec.LookPath,
		Stat:     os.Stat,
		HomeDir:  os.UserHomeDir,
		Run:      ExecRunner{},
		RunWith:  func(o RunOptions) Runner { return ExecRunner{Opts: o} },
	}
}

// Runner は o の実行方法で動く Runner を返す。RunWith が無ければ Run を返す（テスト用）。
func (h *Host) Runner(o RunOptions) Runner {
	if h.RunWith != nil {
		return h.RunWith(o)
	}
	return h.Run
}

// SSHBinary は ssh の設定値から、実行する ssh のパスを決める。
func (h *Host) SSHBinary(setting string) (string, error) {
	return h.binary("ssh", setting)
}

// binary は auto なら <kind> を、<kind> か <kind>.exe の名前指定ならその名前を PATH から探す。
// それ以外はパスとして存在を確かめ、そのまま返す。
func (h *Host) binary(kind, setting string) (string, error) {
	name := setting
	switch setting {
	case "", "auto":
		name = kind
	case kind, kind + ".exe":
	default:
		if _, err := h.Stat(setting); err != nil {
			return "", errors.New(i18n.Tf("platform.binary_setting_missing", map[string]any{"Kind": kind, "Setting": setting}))
		}
		return setting, nil
	}
	if p, err := h.LookPath(name); err == nil {
		return p, nil
	}
	return "", errors.New(i18n.Tf("platform.binary_not_found", map[string]any{"Name": name}))
}

// StateDir は状態ファイルを置くディレクトリを返す。
func (h *Host) StateDir() (string, error) {
	if h.GOOS == "windows" {
		d := h.Getenv("LOCALAPPDATA")
		if d == "" {
			return "", errors.New(i18n.T("platform.localappdata_unset"))
		}
		return filepath.Join(d, "hashigo", "run"), nil
	}
	if d := h.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "hashigo", "run"), nil
	}
	home, err := h.HomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "hashigo", "run"), nil
}

// LogDir は up -d のログを置くディレクトリを返す。状態ファイルのディレクトリと並べる。
func (h *Host) LogDir() (string, error) {
	d, err := h.StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(d), "log"), nil
}
