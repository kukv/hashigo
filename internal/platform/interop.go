package platform

import "path/filepath"

// HostsFile は確認する hosts ファイル1つ。Label は表示用（Windows のときだけ付く）。
type HostsFile struct {
	Label string
	Path  string
}

// HostsFiles は、ブラウザなどが名前解決に使う hosts ファイルの一覧を返す。
func (h *Host) HostsFiles() []HostsFile {
	if h.GOOS == "windows" {
		root := h.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return []HostsFile{{Label: "Windows", Path: filepath.Join(root, "System32", "drivers", "etc", "hosts")}}
	}
	return []HostsFile{{Path: "/etc/hosts"}}
}
