package platform

import (
	"strings"
	"testing"
)

func TestHostsHas(t *testing.T) {
	data := []byte("# comment 127.0.0.1 skip.local\r\n127.0.0.1 localhost app.local # app\r\n::1 v6.local\r\n")
	if !HostsHas(data, "app.local") || !HostsHas(data, "APP.local") {
		t.Error("127.0.0.1 の行にあれば true（大文字小文字は区別しない）")
	}
	if HostsHas(data, "skip.local") || HostsHas(data, "v6.local") || HostsHas(data, "none.local") {
		t.Error("コメントや 127.0.0.1 以外の行は数えない")
	}
}

func TestHostsFiles(t *testing.T) {
	if got := newHost(nil, nil, nil, nil).HostsFiles(); len(got) != 1 || got[0].Path != "/etc/hosts" {
		t.Errorf("Linux = %+v", got)
	}
	wsl := newHost(map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, nil, nil, nil).HostsFiles()
	if len(wsl) != 2 || wsl[0].Label != "WSL" || wsl[1].Path != "/mnt/c/Windows/System32/drivers/etc/hosts" {
		t.Errorf("WSL = %+v", wsl)
	}
	win := newHost(map[string]string{"SystemRoot": `D:\Windows`}, nil, nil, nil)
	win.GOOS = "windows"
	if got := win.HostsFiles(); len(got) != 1 || got[0].Label != "Windows" || !strings.HasPrefix(got[0].Path, `D:\Windows`) {
		t.Errorf("Windows = %+v", got)
	}
}
