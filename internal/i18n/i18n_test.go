package i18n_test

import (
	"testing"

	"golang.org/x/text/language"

	"github.com/kukv/hashigo/internal/i18n"
)

func TestTranslatesInEnglishAndJapanese(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	i18n.SetLanguage(language.English)
	if got := i18n.T("cli.error_prefix"); got != "error:" {
		t.Errorf("en = %q", got)
	}

	i18n.SetLanguage(language.Japanese)
	if got := i18n.T("cli.error_prefix"); got != "エラー:" {
		t.Errorf("ja = %q", got)
	}
}

func TestUnknownIDRendersBang(t *testing.T) {
	if got := i18n.T("no.such"); got != "!no.such" {
		t.Errorf("T = %q", got)
	}
}

func TestCurrentFollowsSetLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	i18n.SetLanguage(language.Japanese)
	if got := i18n.Current(); got != language.Japanese {
		t.Errorf("Current = %v", got)
	}
}

func TestResolveOrder(t *testing.T) {
	cases := []struct {
		name, cfg, os string
		want          language.Tag
	}{
		{"config wins", "ja", "en_US.UTF-8", language.Japanese},
		{"os locale when no config", "", "ja_JP.UTF-8", language.Japanese},
		{"english by default", "", "", language.English},
		{"unsupported falls back to english", "", "de_DE.UTF-8", language.English},
		{"unsupported config falls through to os", "de", "ja_JP.UTF-8", language.Japanese},
	}
	for _, c := range cases {
		if got := i18n.Resolve(c.cfg, c.os); got != c.want {
			t.Errorf("%s: Resolve(%q, %q) = %v, want %v", c.name, c.cfg, c.os, got, c.want)
		}
	}
}

func TestCatalogsHaveTheSameIDs(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	i18n.SetLanguage(language.English)
	en := i18n.IDs()
	i18n.SetLanguage(language.Japanese)
	ja := i18n.IDs()

	inEn := map[string]bool{}
	for _, id := range en {
		inEn[id] = true
	}
	inJa := map[string]bool{}
	for _, id := range ja {
		inJa[id] = true
	}

	var missingFromJa, missingFromEn []string
	for _, id := range en {
		if !inJa[id] {
			missingFromJa = append(missingFromJa, id)
		}
	}
	for _, id := range ja {
		if !inEn[id] {
			missingFromEn = append(missingFromEn, id)
		}
	}
	if len(missingFromJa) > 0 {
		t.Errorf("ja catalog is missing IDs: %v", missingFromJa)
	}
	if len(missingFromEn) > 0 {
		t.Errorf("en catalog is missing IDs: %v", missingFromEn)
	}
}
