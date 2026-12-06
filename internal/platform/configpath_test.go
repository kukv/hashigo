package platform

import (
	"path/filepath"
	"reflect"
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

func TestAWSConfigFor(t *testing.T) {
	h := newHost(nil, nil, nil, nil)
	for _, s := range []string{"", "auto"} {
		env, display, err := h.AWSConfigFor(s)
		if err != nil || env != nil || display != filepath.Join("/home/u", ".aws", "config") {
			t.Errorf("%q = %q, %q, %v", s, env, display, err)
		}
	}
	withEnv := newHost(map[string]string{"AWS_CONFIG_FILE": "/etc/aws/config"}, nil, nil, nil)
	if env, display, _ := withEnv.AWSConfigFor("auto"); env != nil || display != "/etc/aws/config" {
		t.Errorf("auto で AWS_CONFIG_FILE があればそれを表示する: %q, %q", env, display)
	}
	env, display, err := h.AWSConfigFor("/home/u/work/aws_config")
	if err != nil || !reflect.DeepEqual(env, []string{"AWS_CONFIG_FILE=/home/u/work/aws_config"}) || display != "/home/u/work/aws_config" {
		t.Errorf("パス = %q, %q, %v", env, display, err)
	}
}
