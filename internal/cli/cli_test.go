package cli

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/text/language"

	"github.com/kukv/hashigo/internal/i18n"
	"github.com/kukv/hashigo/internal/platform"
)

// testHost は Linux として振る舞う Host。ファイルの存在確認だけは本物を使う。
// 状態ファイルはテストごとの一時ディレクトリに書く。
func testHost(t testing.TB) *platform.Host {
	stateHome := t.TempDir()
	return &platform.Host{
		GOOS: "linux",
		Getenv: func(k string) string {
			if k == "XDG_STATE_HOME" {
				return stateHome
			}
			return ""
		},
		ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist },
		LookPath: func(name string) (string, error) {
			if name == "ssh" {
				return "/usr/bin/ssh", nil
			}
			return "", exec.ErrNotFound
		},
		Stat:    os.Stat,
		HomeDir: func() (string, error) { return "/home/u", nil },
		Run:     platform.ExecRunner{},
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hashigo.yaml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	d := Deps{Host: testHost(t), Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, IsTTY: func() bool { return false }}
	code := Run(context.Background(), d, args)
	return code, out.String(), errOut.String()
}

const cmdYAML = `
hosts:
  bastion: { host: bastion.example.com, user: ec2-user }
  inner: { host: 10.0.1.10, user: admin, via: bastion }
tunnels:
  prod-db:
    via: inner
    forwards:
      - 15432:db.internal:5432
      - 16379:redis.internal:6379
  web:
    host: app1
    keepalive: 45s
    forwards:
      - { local: "127.0.0.1:8080", remote: "localhost:80" }
`

func TestValidateCmd(t *testing.T) {
	p := writeConfig(t, cmdYAML)
	code, out, _ := run(t, "validate", "--config", p)
	if code != 0 || !strings.Contains(out, "OK: "+p) {
		t.Fatalf("code=%d out=%q", code, out)
	}

	bad := writeConfig(t, "tunnels:\n  t1:\n    hots: x\n")
	code, _, errOut := run(t, "validate", "--config", bad)
	if code != 1 || !strings.Contains(errOut, bad+":3:") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

func TestCmdCmd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("パス区切りが異なるため Unix 系でのみ確認する")
	}
	p := writeConfig(t, cmdYAML)
	code, out, errOut := run(t, "cmd", "--config", p, "prod-db", "web")
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, errOut)
	}
	want := `# Environment: linux
# prod-db  ssh=/usr/bin/ssh  ssh_config=/home/u/.ssh/config
/usr/bin/ssh -N -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 -o ServerAliveCountMax=3 -o BatchMode=yes -J ec2-user@bastion.example.com -L 127.0.0.1:15432:db.internal:5432 -L 127.0.0.1:16379:redis.internal:6379 -- admin@10.0.1.10
# web  ssh=/usr/bin/ssh  ssh_config=/home/u/.ssh/config
/usr/bin/ssh -N -o ExitOnForwardFailure=yes -o ServerAliveInterval=45 -o ServerAliveCountMax=3 -o BatchMode=yes -L 127.0.0.1:8080:localhost:80 -- app1
`
	if out != want {
		t.Errorf("cmd の出力 =\n%s\nwant\n%s", out, want)
	}
}

// mapRunner は「コマンド 引数...」をキーに出力を返す Runner。
type mapRunner map[string]string

func (m mapRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	out, ok := m[key]
	if !ok {
		return nil, fmt.Errorf("想定外の呼び出し: %s", key)
	}
	return []byte(out), nil
}

func runWith(t *testing.T, h *platform.Host, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	d := Deps{Host: h, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, IsTTY: func() bool { return false }}
	code := Run(context.Background(), d, args)
	return code, out.String(), errOut.String()
}

func TestCmdSSHConfig(t *testing.T) {
	p := writeConfig(t, "defaults:\n  ssh_config: /home/u/work/ssh_config\ntunnels:\n  t: { host: x, forwards: [\"1:a:1\"] }\n")
	code, out, errOut := run(t, "cmd", "--config", p, "t")
	if code != 0 || !strings.Contains(out, "ssh_config=/home/u/work/ssh_config") || !strings.Contains(out, "-o BatchMode=yes -F /home/u/work/ssh_config -L") {
		t.Fatalf("code=%d out=%s stderr=%s", code, out, errOut)
	}
}

func TestShellJoin(t *testing.T) {
	got := shellJoin([]string{"/usr/bin/ssh", "-o", "Foo=bar baz", "it's"})
	if got != `/usr/bin/ssh -o 'Foo=bar baz' 'it'\''s'` {
		t.Errorf("shellJoin = %s", got)
	}
	if got := shellJoin([]string{"[::1]:8080:host:80"}); got != `'[::1]:8080:host:80'` {
		t.Errorf("IPv6 は quote される: %s", got)
	}
}

// プロセスの LANG / LC_ALL ではなく、Deps.Locale だけで言語を決める。
func TestRunIgnoresProcessLocaleWhenDepsLocaleEmpty(t *testing.T) {
	t.Setenv("LANG", "ja_JP.UTF-8")
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	Run(context.Background(), Deps{Host: testHost(t), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, []string{"version"})
	if got := i18n.Current(); got != language.English {
		t.Errorf("Current = %v, want English", got)
	}
}

// 前の Run の言語を引きずらない。
func TestRunResetsLanguageEachTime(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	d := Deps{Host: testHost(t), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Locale: "ja_JP.UTF-8"}
	Run(context.Background(), d, []string{"version"})
	if got := i18n.Current(); got != language.Japanese {
		t.Errorf("Current = %v, want Japanese", got)
	}

	d.Locale = ""
	Run(context.Background(), d, []string{"version"})
	if got := i18n.Current(); got != language.English {
		t.Errorf("Current = %v, want English", got)
	}
}

// 設定ファイルの language が表示言語を決める。
func TestConfigLanguageSwitchesLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	p := writeConfig(t, "language: ja\n")
	d := Deps{Host: testHost(t), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	if code := Run(context.Background(), d, []string{"validate", "--config", p}); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if got := i18n.Current(); got != language.Japanese {
		t.Errorf("Current = %v, want Japanese", got)
	}
}

// 対象を指定しない down / logs でも、設定の language が表示言語を決める。
func TestNoArgDaemonCommandsUseConfigLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	cases := map[string]string{
		"logs": "動いているバックグラウンドの up がありません",
		"down": "止めるバックグラウンドの up がありません",
	}
	for cmd, want := range cases {
		p := writeConfig(t, "language: ja\n")
		var errOut bytes.Buffer
		d := Deps{Host: testHost(t), Stdout: &bytes.Buffer{}, Stderr: &errOut}
		if code := Run(context.Background(), d, []string{cmd, "--config", p}); code == 0 {
			t.Fatalf("%s: 動いている up が無いのに成功した", cmd)
		}
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("%s: 日本語のメッセージが出ない: %q", cmd, errOut.String())
		}
	}
}

// language が不正なら OS のロケールで決めた言語でそのエラーを出す。
func TestInvalidConfigLanguageFallsBackToLocale(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	for _, v := range []string{"de", "ja-JP", "JA"} {
		p := writeConfig(t, "language: "+v+"\n")
		var errOut bytes.Buffer
		d := Deps{Host: testHost(t), Stdout: &bytes.Buffer{}, Stderr: &errOut, Locale: "en_US.UTF-8"}
		if code := Run(context.Background(), d, []string{"validate", "--config", p}); code != 1 {
			t.Fatalf("%s: code=%d", v, code)
		}
		if want := `language must be en or ja: "` + v + `"`; !strings.Contains(errOut.String(), want) {
			t.Errorf("%s: stderr = %q, want %q を含む", v, errOut.String(), want)
		}
	}
}

// 設定ファイルの language: ja が、検証エラーの文言も日本語にする。
func TestConfigLanguageTranslatesValidationErrors(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	p := writeConfig(t, "language: ja\ntunnels:\n  t1:\n    forwards: [\"15432:db:5432\"]\n")
	var errOut bytes.Buffer
	d := Deps{Host: testHost(t), Stdout: &bytes.Buffer{}, Stderr: &errOut}
	if code := Run(context.Background(), d, []string{"validate", "--config", p}); code != 1 {
		t.Fatalf("code=%d", code)
	}
	if want := "host か via のどちらか一方を書きます"; !strings.Contains(errOut.String(), want) {
		t.Errorf("stderr = %q, want %q を含む", errOut.String(), want)
	}
}

// 日本語のロケールなら --help が日本語になり、訳し漏れの ID も残らない。
func TestHelpInJapanese(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	var out bytes.Buffer
	d := Deps{Host: testHost(t), Stdout: &out, Stderr: &bytes.Buffer{}, Locale: "ja_JP.UTF-8"}
	if code := Run(context.Background(), d, []string{"--help"}); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if want := "多段 SSH のポートフォワードをまとめて起動・停止・監視する"; !strings.Contains(out.String(), want) {
		t.Errorf("stdout = %q, want %q を含む", out.String(), want)
	}
	i18n.AssertNoUnresolvedIDs(t, out.String())
}

// ロケールが空なら --help は英語だけで、訳し漏れの ID も残らない。
func TestHelpInEnglish(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	japanese := regexp.MustCompile(`[ぁ-んァ-ン一-龥]`)
	for _, args := range [][]string{{"--help"}, {"up", "--help"}, {"logs", "--help"}, {"down", "--help"}, {"status", "--help"}, {"doctor", "--help"}, {"cmd", "--help"}, {"version", "--help"}, {"validate", "--help"}} {
		var out bytes.Buffer
		d := Deps{Host: testHost(t), Stdout: &out, Stderr: &bytes.Buffer{}}
		if code := Run(context.Background(), d, args); code != 0 {
			t.Fatalf("%v: code=%d", args, code)
		}
		if m := japanese.FindString(out.String()); m != "" {
			t.Errorf("%v: 英語の出力に日本語 %q が含まれる:\n%s", args, m, out.String())
		}
		i18n.AssertNoUnresolvedIDs(t, out.String())
	}
}
