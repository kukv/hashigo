// Package platform は OS の差分を引き受ける。
package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Runner は外部コマンドを実行して標準出力を返す。
type Runner interface {
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

// RunOptions は外部コマンドの実行方法。
type RunOptions struct {
	Env         []string // 追加する環境変数（KEY=VALUE）
	Interactive bool     // 端末の stdin と stderr をつなぐ（MFA の入力など）
	Combined    bool     // stderr も出力に含める（ssh -V など）
}

// ExecRunner は os/exec で実際に実行する Runner。ゼロ値は stdout だけを返す。
type ExecRunner struct{ Opts RunOptions }

func (r ExecRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(r.Opts.Env) > 0 {
		cmd.Env = append(os.Environ(), r.Opts.Env...)
	}
	var errBuf bytes.Buffer
	if r.Opts.Interactive {
		// 端末にも出しつつ、エラー表示用に stderr を手元にも残す。
		// cmd.Stderr を設定すると ExitError.Stderr が埋まらないため。
		cmd.Stdin, cmd.Stderr = os.Stdin, io.MultiWriter(os.Stderr, &errBuf)
	}
	if r.Opts.Combined {
		return cmd.CombinedOutput()
	}
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) == 0 {
		ee.Stderr = errBuf.Bytes()
	}
	return out, err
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

// AWSBinary は aws の設定値から、実行する aws のパスを決める。
func (h *Host) AWSBinary(setting string) (string, error) {
	return h.binary("aws", setting)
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
			return "", fmt.Errorf("%s に指定したファイルがありません: %s", kind, setting)
		}
		return setting, nil
	}
	if p, err := h.LookPath(name); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("%s が見つかりません", name)
}

// StateDir は状態ファイルを置くディレクトリを返す。
func (h *Host) StateDir() (string, error) {
	if h.GOOS == "windows" {
		d := h.Getenv("LOCALAPPDATA")
		if d == "" {
			return "", errors.New("LOCALAPPDATA が設定されていないため、状態ファイルの場所を決められません")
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
