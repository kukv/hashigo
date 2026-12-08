package main

import (
	"errors"
	"testing"
)

func TestOSLocale(t *testing.T) {
	t.Parallel()

	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	system := func(v string, err error) func() (string, error) {
		return func() (string, error) { return v, err }
	}
	notCalled := func() (string, error) {
		t.Error("system locale must not be consulted when an environment variable is set")
		return "", nil
	}

	tests := []struct {
		name   string
		env    map[string]string
		system func() (string, error)
		want   string
	}{
		{"LC_ALL wins over LC_MESSAGES and LANG", map[string]string{"LC_ALL": "ja_JP.UTF-8", "LC_MESSAGES": "en_US", "LANG": "en_US"}, notCalled, "ja_JP.UTF-8"},
		{"LC_MESSAGES is used when LC_ALL is empty", map[string]string{"LC_MESSAGES": "ja_JP", "LANG": "en_US"}, notCalled, "ja_JP"},
		{"LANG is used last", map[string]string{"LANG": "ja_JP.UTF-8"}, notCalled, "ja_JP.UTF-8"},
		{"LANG=C is returned as is", map[string]string{"LANG": "C"}, notCalled, "C"},
		{"all empty falls back to the system locale", nil, system("ja-JP", nil), "ja-JP"},
		{"all empty and system error gives empty", nil, system("", errors.New("boom")), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := osLocale(env(tt.env), tt.system); got != tt.want {
				t.Errorf("osLocale = %q, want %q", got, tt.want)
			}
		})
	}
}
