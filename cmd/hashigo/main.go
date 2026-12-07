// Command hashigo は YAML に定義した多段 SSH のポートフォワードをまとめて起動・停止する。
package main

import (
	"context"
	"os"

	"github.com/jeandeaual/go-locale"
	"golang.org/x/term"

	"github.com/kukv/hashigo/internal/cli"
	"github.com/kukv/hashigo/internal/platform"
)

// osLocale は表示言語を決めるための OS のロケールを返す。LC_ALL、LC_MESSAGES、LANG の
// 順に最初に設定されているものを使い、どれも無ければ OS の設定（system）を見る。
// system は macOS や Windows のように環境変数を使わない OS のための代わりで、
// 環境変数があるときは呼ばない。取れなければ空を返す（英語になる）。
func osLocale(getenv func(string) string, system func() (string, error)) string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(k); v != "" {
			return v
		}
	}
	v, err := system()
	if err != nil {
		return ""
	}
	return v
}

func main() {
	d := cli.Deps{
		Host:   platform.Detect(),
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Locale: osLocale(os.Getenv, locale.GetLocale),
		IsTTY:  func() bool { return term.IsTerminal(int(os.Stdin.Fd())) },
		StdoutTTY: func() bool {
			return term.IsTerminal(int(os.Stdout.Fd())) && platform.EnableVT(os.Stdout)
		},
	}
	os.Exit(cli.Run(context.Background(), d, os.Args[1:]))
}
