//go:build !linux && !darwin && !windows

package platform

import (
	"errors"
	"time"

	"github.com/kukv/hashigo/internal/i18n"
)

// StartToken はこの OS では未対応。
func StartToken(int) (string, error) {
	return "", errors.New(i18n.T("platform.starttime_unsupported"))
}

// StartTime はこの OS では未対応。状態ファイルはすべて残骸とみなされる。
func StartTime(int) (time.Time, error) {
	return time.Time{}, errors.New(i18n.T("platform.starttime_unsupported"))
}
