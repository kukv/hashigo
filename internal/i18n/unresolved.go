package i18n

import "regexp"

// unresolvedPattern は render() が未定義のメッセージ ID に対して返す形にあたる。
// 「!」の直後にドット区切りの識別子が続く。メッセージ ID には必ずドットが
// 1 つ以上あるので、「!」で終わる普通の文には一致しない。
var unresolvedPattern = regexp.MustCompile(`!([a-z0-9_]+(?:\.[a-z0-9_]+)+)`)

// UnresolvedIDs は、描画した文字列のうち解決できなかったメッセージ ID を、
// 現れた順に返す。空でなければ、使っている言語のカタログに無い ID を
// コードが求めている。
func UnresolvedIDs(rendered string) []string {
	matches := unresolvedPattern.FindAllStringSubmatch(rendered, -1)
	if len(matches) == 0 {
		return nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m[1]
	}
	return ids
}

// TestingT は AssertNoUnresolvedIDs が必要とする *testing.T の一部。
// internal/i18n は自分たちの他のパッケージに依存しない。インタフェースで受けて、
// このファイルを標準ライブラリだけにしている。
type TestingT interface {
	Helper()
	Errorf(format string, args ...any)
}

// AssertNoUnresolvedIDs は、描画した文字列に、使っている言語のカタログに無い
// メッセージ ID が含まれていれば t を失敗させる。
func AssertNoUnresolvedIDs(t TestingT, rendered string) {
	t.Helper()
	for _, id := range UnresolvedIDs(rendered) {
		t.Errorf("rendered output has unresolved message ID %q", id)
	}
}
