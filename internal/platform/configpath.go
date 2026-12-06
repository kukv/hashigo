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

// AWSConfigFor は aws_config の設定値から、aws に渡す環境変数と表示用のパスを返す。
// auto は AWS_CONFIG_FILE か ~/.aws/config を使い、それ以外はそのパスを AWS_CONFIG_FILE に渡す。
func (h *Host) AWSConfigFor(setting string) (env []string, display string, err error) {
	if setting == "" || setting == "auto" {
		if p := h.Getenv("AWS_CONFIG_FILE"); p != "" {
			return nil, p, nil
		}
		home, err := h.HomeDir()
		return nil, filepath.Join(home, ".aws", "config"), err
	}
	return []string{"AWS_CONFIG_FILE=" + setting}, setting, nil
}
