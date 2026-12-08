// Package config は設定ファイルの読み込み・正規化・名前解決・検証を行う。
package config

import (
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/kukv/hashigo/internal/i18n"
)

const defaultBind = "127.0.0.1"

// ForwardType は転送の種類。
type ForwardType string

const (
	ForwardLocal   ForwardType = "local"
	ForwardRemote  ForwardType = "remote"
	ForwardDynamic ForwardType = "dynamic"
)

// Forward は待ち受けポートから宛先への転送1本。
type Forward struct {
	Type     ForwardType // パーサーが必ず埋める
	Bind     string      // 待ち受けアドレス。remote ではサーバー側で、省略なら ""
	Port     int         // 待ち受けポート
	DestHost string      // 宛先。dynamic では ""
	DestPort int         // 宛先。dynamic では 0
}

// LocalAddr は待ち受けアドレスを host:port の形で返す。
func (f Forward) LocalAddr() string {
	return net.JoinHostPort(f.Bind, strconv.Itoa(f.Port))
}

// ListensLocally は待ち受けがこのマシン側かどうかを返す。
func (f Forward) ListensLocally() bool {
	return f.Type != ForwardRemote
}

// ParseForward は短縮記法 ローカルポート:宛先ホスト:宛先ポート を解釈する。
func ParseForward(s string) (Forward, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return Forward{}, errors.New(i18n.Tf("config.forward_format", map[string]any{"Value": strconv.Quote(s)}))
	}
	lp, err := parsePort(parts[0])
	if err != nil {
		return Forward{}, err
	}
	if parts[1] == "" {
		return Forward{}, errors.New(i18n.Tf("config.forward_dest_host_empty", map[string]any{"Value": strconv.Quote(s)}))
	}
	rp, err := parsePort(parts[2])
	if err != nil {
		return Forward{}, err
	}
	return Forward{Type: ForwardLocal, Bind: defaultBind, Port: lp, DestHost: parts[1], DestPort: rp}, nil
}

// parseDetailedForward は詳細記法 {type, local, remote} を解釈する。typ が空なら local。
func parseDetailedForward(typ, local, remote string) (Forward, error) {
	switch ForwardType(typ) {
	case "", ForwardLocal:
		bind, port, err := parseListen("local", local, defaultBind)
		if err != nil {
			return Forward{}, err
		}
		h, p, err := parseDest("remote", remote)
		if err != nil {
			return Forward{}, err
		}
		return Forward{Type: ForwardLocal, Bind: bind, Port: port, DestHost: h, DestPort: p}, nil
	case ForwardRemote:
		h, p, err := parseDest("local", local)
		if err != nil {
			return Forward{}, err
		}
		if remote == "" {
			return Forward{}, errors.New(i18n.T("config.forward_remote_missing"))
		}
		bind, port, err := parseListen("remote", remote, "")
		if err != nil {
			return Forward{}, err
		}
		return Forward{Type: ForwardRemote, Bind: bind, Port: port, DestHost: h, DestPort: p}, nil
	case ForwardDynamic:
		if remote != "" {
			return Forward{}, errors.New(i18n.Tf("config.forward_dynamic_remote", map[string]any{"Value": strconv.Quote(remote)}))
		}
		bind, port, err := parseListen("local", local, defaultBind)
		if err != nil {
			return Forward{}, err
		}
		return Forward{Type: ForwardDynamic, Bind: bind, Port: port}, nil
	default:
		return Forward{}, errors.New(i18n.Tf("config.forward_type_invalid", map[string]any{"Value": strconv.Quote(typ)}))
	}
}

// parseListen（key は利用者が書いたキー名で、エラー文言に使う）は待ち受け側の ポート番号 か アドレス:ポート を解釈する。アドレスが無ければ defBind を使う。
func parseListen(key, s, defBind string) (string, int, error) {
	if s == "" {
		return "", 0, errors.New(i18n.Tf("config.forward_key_missing", map[string]any{"Key": key}))
	}
	bind := defBind
	if strings.Contains(s, ":") {
		h, p, err := net.SplitHostPort(s)
		if err != nil {
			return "", 0, errors.New(i18n.Tf("config.forward_listen_format", map[string]any{"Key": key, "Value": strconv.Quote(s)}))
		}
		if h != "" {
			bind = h
		}
		s = p
	}
	port, err := parsePort(s)
	if err != nil {
		return "", 0, err
	}
	return bind, port, nil
}

// parseDest（key は利用者が書いたキー名で、エラー文言に使う）は宛先の 宛先ホスト:宛先ポート を解釈する。
func parseDest(key, s string) (string, int, error) {
	h, p, err := net.SplitHostPort(s)
	if err != nil || h == "" {
		return "", 0, errors.New(i18n.Tf("config.forward_dest_format", map[string]any{"Key": key, "Value": strconv.Quote(s)}))
	}
	port, err := parsePort(p)
	if err != nil {
		return "", 0, err
	}
	return h, port, nil
}

func parsePort(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New(i18n.Tf("config.port_invalid", map[string]any{"Value": strconv.Quote(s)}))
	}
	return n, nil
}
