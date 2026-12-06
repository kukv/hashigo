package platform

import (
	"path/filepath"
	"testing"
)

func TestSSHConfigFor(t *testing.T) {
	h := newHost(nil, nil, nil, nil)
	for _, s := range []string{"", "auto"} {
		arg, display, err := h.SSHConfigFor(s)
		if err != nil || arg != "" || display != filepath.Join("/home/u", ".ssh", "config") {
			t.Errorf("%q = %q, %q, %v", s, arg, display, err)
		}
	}
	arg, display, err := h.SSHConfigFor("/home/u/work/ssh_config")
	if err != nil || arg != "/home/u/work/ssh_config" || display != "/home/u/work/ssh_config" {
		t.Errorf("パス = %q, %q, %v", arg, display, err)
	}
}
