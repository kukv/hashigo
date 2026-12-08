// Package i18n はメッセージカタログを読み込み、表示言語に合わせた文字列を返す。
package i18n

import (
	"embed"
	"slices"
	"sort"
	"sync"

	"github.com/goccy/go-yaml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed locales/*.yaml
var localeFS embed.FS

// supported はカタログのある言語。優先したい順に並べる。
var supported = []language.Tag{language.English, language.Japanese}

var (
	loadOnce  sync.Once
	mu        sync.RWMutex
	bundle    *goi18n.Bundle
	localizer *goi18n.Localizer
	catalog   = map[language.Tag][]string{}
	current   = language.English
)

// load はカタログを最初に使うときに一度だけ読み込む。init で読むと、
// メッセージを出さないプロセス（偽の ssh として動くテストバイナリなど）まで
// 起動のたびに読み込みを待つことになる。
func load() {
	loadOnce.Do(func() {
		b := goi18n.NewBundle(language.English)
		b.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)
		for _, name := range []string{"locales/active.en.yaml", "locales/active.ja.yaml"} {
			f, err := b.LoadMessageFileFS(localeFS, name)
			if err != nil {
				// カタログは埋め込み済みなので、ここでの失敗はビルド時のバグ。
				panic(err)
			}
			ids := make([]string, 0, len(f.Messages))
			for _, m := range f.Messages {
				ids = append(ids, m.ID)
			}
			sort.Strings(ids)
			catalog[f.Tag] = ids
		}
		mu.Lock()
		defer mu.Unlock()
		bundle = b
		localizer = goi18n.NewLocalizer(bundle, current.String())
	})
}

// SetLanguage は表示言語を切り替える。
func SetLanguage(tag language.Tag) {
	load()
	mu.Lock()
	defer mu.Unlock()
	current = tag
	localizer = goi18n.NewLocalizer(bundle, tag.String())
}

// Current は今の表示言語を返す。
func Current() language.Tag {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Resolve は表示言語を決める。設定ファイルの language、OS のロケール、
// 英語の順に見る。カタログの無い言語は飛ばして次の候補に回す。
func Resolve(configLang, osLocale string) language.Tag {
	matcher := language.NewMatcher(supported)
	for _, candidate := range []string{configLang, osLocale} {
		if candidate == "" {
			continue
		}
		// language.Parse はエラーを返しても、できる範囲のタグを返す。
		// "en_US.UTF-8" のような POSIX 形式でも基底の言語は取れる。
		// まったく解釈できない入力は language.Und になり、下の
		// 一致度の確認ではじかれる。
		tag, _ := language.Parse(candidate)
		if _, index, conf := matcher.Match(tag); conf != language.No {
			return supported[index]
		}
	}
	return language.English
}

// IDs は今の言語のカタログにあるメッセージ ID を、ソートして返す。
func IDs() []string {
	load()
	mu.RLock()
	defer mu.RUnlock()
	return slices.Clone(catalog[current])
}

// T はテンプレートの値なしでメッセージを返す。
func T(id string) string {
	return render(&goi18n.LocalizeConfig{MessageID: id})
}

// Tf はテンプレートの値つきでメッセージを返す。例: {"Name": "..."}。
func Tf(id string, data map[string]any) string {
	return render(&goi18n.LocalizeConfig{MessageID: id, TemplateData: data})
}

// Tn は件数 n で文言が変わるメッセージを返す。テンプレート変数は .Count。
func Tn(id string, n int) string {
	return render(&goi18n.LocalizeConfig{
		MessageID:    id,
		PluralCount:  n,
		TemplateData: map[string]any{"Count": n},
	})
}

func render(cfg *goi18n.LocalizeConfig) string {
	load()
	mu.RLock()
	l := localizer
	mu.RUnlock()
	s, err := l.Localize(cfg)
	if err != nil {
		// ID が無いのはプログラムの誤り。空文字で返すと追いにくいので、
		// 「!ID」の形で表に出す。
		return "!" + cfg.MessageID
	}
	return s
}
