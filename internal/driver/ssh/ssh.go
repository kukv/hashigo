// Package ssh は ssh / ssh.exe でポートフォワードを張るドライバ。
package ssh

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/driver"
)

// Options は SSH ドライバの入力。
type Options struct {
	Tunnel     string
	Bin        string
	Route      config.Route
	Forwards   []config.Forward
	Keepalive  time.Duration
	ConfigFile string // -F に渡す ssh config。空なら付けない
}

// Driver は1トンネルを1つの ssh プロセスで張る。
type Driver struct{ o Options }

// New は SSH ドライバを作る。
func New(o Options) *Driver { return &Driver{o: o} }

func bracket(host string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

// args は ssh の引数を組み立てる。
func (d *Driver) args() []string {
	ka := int(math.Ceil(d.o.Keepalive.Seconds()))
	if ka < 1 {
		ka = 1
	}
	args := []string{
		"-N",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=" + strconv.Itoa(ka),
		"-o", "ServerAliveCountMax=3",
		"-o", "BatchMode=yes",
	}
	if d.o.ConfigFile != "" {
		args = append(args, "-F", d.o.ConfigFile)
	}
	if len(d.o.Route.Jumps) > 0 {
		args = append(args, "-J", strings.Join(d.o.Route.Jumps, ","))
	}
	for _, f := range d.o.Forwards {
		switch f.Type {
		case config.ForwardRemote:
			spec := fmt.Sprintf("%d:%s:%d", f.Port, bracket(f.DestHost), f.DestPort)
			if f.Bind != "" {
				spec = bracket(f.Bind) + ":" + spec
			}
			args = append(args, "-R", spec)
		case config.ForwardDynamic:
			args = append(args, "-D", fmt.Sprintf("%s:%d", bracket(f.Bind), f.Port))
		default:
			args = append(args, "-L", fmt.Sprintf("%s:%d:%s:%d", bracket(f.Bind), f.Port, bracket(f.DestHost), f.DestPort))
		}
	}
	return append(args, "--", d.o.Route.Dest)
}

// Preview は起動する ssh プロセスを返す。
func (d *Driver) Preview() []driver.ProcessSpec {
	var ports, remote []driver.Listen
	for _, f := range d.o.Forwards {
		l := driver.Listen{Addr: f.Bind, Port: f.Port}
		if f.ListensLocally() {
			ports = append(ports, l)
		} else {
			remote = append(remote, l)
		}
	}
	return []driver.ProcessSpec{{Tunnel: d.o.Tunnel, Path: d.o.Bin, Args: d.args(), Ports: ports, Remote: remote}}
}

// Prepare は Preview と同じものを返す。
func (d *Driver) Prepare(context.Context) ([]driver.ProcessSpec, error) { return d.Preview(), nil }
