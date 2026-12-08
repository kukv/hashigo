package i18n

import (
	"fmt"
	"os"
	"testing"
)

// TestMain は、どのテストよりも先に、import しただけではカタログを読まないことを確かめる。
// hashigo を import するプロセス（偽の ssh として動くテストバイナリなど）が、
// 起動のたびにカタログの読み込みを待たないようにするため。
func TestMain(m *testing.M) {
	if bundle != nil {
		fmt.Fprintln(os.Stderr, "import しただけでカタログを読み込んでいる")
		os.Exit(1)
	}
	os.Exit(m.Run())
}
