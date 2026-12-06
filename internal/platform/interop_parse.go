package platform

import "strings"

func lines(out []byte) []string {
	return strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n")
}

// HostsHas は hosts ファイルに「127.0.0.1 <name>」の行があるかを返す。
func HostsHas(data []byte, name string) bool {
	for _, line := range lines(data) {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "127.0.0.1" {
			continue
		}
		for _, h := range f[1:] {
			if strings.EqualFold(h, name) {
				return true
			}
		}
	}
	return false
}
