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

func main() {
	osLocale, _ := locale.GetLocale() // 取れなければ空のまま（英語になる）
	d := cli.Deps{
		Host:   platform.Detect(),
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Locale: osLocale,
		IsTTY:  func() bool { return term.IsTerminal(int(os.Stdin.Fd())) },
		StdoutTTY: func() bool {
			return term.IsTerminal(int(os.Stdout.Fd())) && platform.EnableVT(os.Stdout)
		},
	}
	os.Exit(cli.Run(context.Background(), d, os.Args[1:]))
}
