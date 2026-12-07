package cli

import (
	"context"
	"os"
	"testing"

	"github.com/kukv/hashigo/internal/platform"
	"github.com/kukv/hashigo/internal/testutil/fakebin"
)

// cliMainEnv が 1 なら、テストバイナリ自身を hashigo として動かす（up -d が再実行する子）。
const cliMainEnv = "HASHIGO_CLI_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(cliMainEnv) == "1" {
		// この子が起動する ssh は偽 ssh として動かす
		_ = os.Unsetenv(cliMainEnv)
		_ = os.Setenv("HASHIGO_FAKE", "1")
		d := Deps{Host: platform.Detect(), Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, IsTTY: func() bool { return false }}
		os.Exit(Run(context.Background(), d, os.Args[1:]))
	}
	if fakebin.Enabled() {
		fakebin.Main()
	}
	os.Exit(m.Run())
}
