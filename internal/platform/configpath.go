package platform

import "path/filepath"

// SSHConfigFor は ssh_config の設定値から、-F に渡す値（空なら付けない）と表示用のパスを返す。
// auto は ssh の既定（~/.ssh/config）を使い、それ以外はそのパスを渡す。
func (h *Host) SSHConfigFor(setting string) (arg, display string, err error) {
	if setting == "" || setting == "auto" {
		home, err := h.HomeDir()
		return "", filepath.Join(home, ".ssh", "config"), err
	}
	return setting, setting, nil
}
