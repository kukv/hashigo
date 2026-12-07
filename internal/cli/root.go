// Package cli は hashigo のサブコマンドを定義する。
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
)

// Deps はコマンドが使う外部とのつなぎ目。テストで差し替える。
type Deps struct {
	Host      *platform.Host
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	IsTTY     func() bool // stdin が端末か（protected の確認に使う）
	StdoutTTY func() bool // stdout が色を出せる端末か。nil なら端末ではない
	Locale    string      // OS のロケール（例: ja_JP.UTF-8）。空なら英語
}

type app struct {
	d          Deps
	configPath string
	logPath    string // up -d で起動された子のとき、出力を書くログファイル
}

// Run はコマンドを実行し、終了コードを返す。
func Run(ctx context.Context, d Deps, args []string) int {
	i18n.SetLanguage(i18n.Resolve("", d.Locale))
	a := &app{d: d}
	root := &cobra.Command{
		Use:           "hashigo",
		Short:         i18n.T("cli.short.root"),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&a.configPath, "config", "", i18n.T("cli.flag.config"))
	root.SetArgs(args)
	root.SetIn(d.Stdin)
	root.SetOut(d.Stdout)
	root.SetErr(d.Stderr)
	root.AddCommand(newVersionCmd(), a.validateCmd(), a.cmdCmd(), a.upCmd(), a.downCmd(), a.logsCmd(), a.statusCmd(), a.doctorCmd())

	if err := root.ExecuteContext(ctx); err != nil {
		if !errors.Is(err, errQuiet) {
			printError(a.d.Stderr, err) // up -d の子ではログファイルに書く
		}
		return 1
	}
	return 0
}

// errQuiet は、結果を出力済みで、終了コード 1 だけを返すときのエラー。
var errQuiet = errors.New("exit status 1")

func printError(w io.Writer, err error) {
	var multi interface{ Lines() []string }
	if errors.As(err, &multi) {
		for _, l := range multi.Lines() {
			_, _ = fmt.Fprintln(w, l)
		}
		return
	}
	_, _ = fmt.Fprintln(w, i18n.T("cli.error_prefix"), err)
}

// load は設定ファイルを探して読み込む。
func (a *app) load() (*config.Config, string, error) {
	p, err := config.Find(a.configPath, a.d.Host)
	if err != nil {
		return nil, "", err
	}
	a.applyLanguage(p)
	cfg, err := config.Load(p)
	return cfg, p, err
}

// applyLanguage は設定ファイルの language で表示言語を決める。language が無ければ何もしない。
func (a *app) applyLanguage(path string) {
	l := config.PeekLanguage(path)
	if l == "" {
		return
	}
	// 不正な値（ja-JP、JA など）は検証でエラーにするので、OS のロケールで言語を決める。
	if l != "en" && l != "ja" {
		l = ""
	}
	i18n.SetLanguage(i18n.Resolve(l, a.d.Locale))
}
