package config

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/kukv/hashigo/internal/i18n"
)

// SettingsYAML は継承できるキーの YAML 表現。デコード専用で、パッケージ外からは使わない。
type SettingsYAML struct {
	SSH       string `yaml:"ssh"`
	SSHConfig string `yaml:"ssh_config"`
	Keepalive string `yaml:"keepalive"`
	Reconnect *bool  `yaml:"reconnect"`
}

type rawFile struct {
	Language     string               `yaml:"language"`
	Include      []string             `yaml:"include"`
	Defaults     *SettingsYAML        `yaml:"defaults"`
	Hosts        map[string]rawHost   `yaml:"hosts"`
	Tunnels      map[string]rawTunnel `yaml:"tunnels"`
	Groups       map[string][]string  `yaml:"groups"`
	Environments map[string]rawEnv    `yaml:"environments"`
}

type rawHost struct {
	Host string `yaml:"host"`
	User string `yaml:"user"`
	Via  string `yaml:"via"`
}

type rawEnv struct {
	SettingsYAML `yaml:",inline"`
	Protected    bool                 `yaml:"protected"`
	Hosts        map[string]rawHost   `yaml:"hosts"`
	Tunnels      map[string]rawTunnel `yaml:"tunnels"`
}

type rawTunnel struct {
	SettingsYAML `yaml:",inline"`
	Type         string       `yaml:"type"`
	Host         string       `yaml:"host"`
	Via          string       `yaml:"via"`
	Hostname     string       `yaml:"hostname"`
	Forwards     []rawForward `yaml:"forwards"`
}

// rawForward は forwards の短縮記法（文字列）と詳細記法（{type, local, remote}）の両方を受ける。
type rawForward struct {
	Forward
	Err error
}

func (f *rawForward) UnmarshalYAML(unmarshal func(any) error) error {
	var v any
	if err := unmarshal(&v); err != nil {
		return err
	}
	switch x := v.(type) {
	case string:
		f.Forward, f.Err = ParseForward(x)
	case map[string]any:
		var typ, local, remote string
		for k, val := range x {
			switch k {
			case "type":
				typ = fmt.Sprint(val)
			case "local":
				local = fmt.Sprint(val)
			case "remote":
				remote = fmt.Sprint(val)
			default:
				f.Err = errors.New(i18n.Tf("config.forward_unknown_key", map[string]any{"Key": strconv.Quote(k)}))
				return nil
			}
		}
		f.Forward, f.Err = parseDetailedForward(typ, local, remote)
	default:
		f.Err = errors.New(i18n.T("config.forward_shape"))
	}
	return nil
}
