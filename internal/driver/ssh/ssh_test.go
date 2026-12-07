package ssh

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kukv/hashigo/internal/config"
	"github.com/kukv/hashigo/internal/driver"
)

func TestArgs(t *testing.T) {
	d := New(Options{
		Tunnel: "dev.db",
		Bin:    "/usr/bin/ssh",
		Route:  config.Route{Dest: "admin@10.0.1.10", Jumps: []string{"ec2-user@bastion", "10.0.0.2"}},
		Forwards: []config.Forward{
			{Type: config.ForwardLocal, Bind: "127.0.0.1", Port: 15432, DestHost: "db.internal", DestPort: 5432},
			{Type: config.ForwardLocal, Bind: "::1", Port: 16379, DestHost: "fd00::1", DestPort: 6379},
		},
		Keepalive: 30 * time.Second,
	})
	want := "-N -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 -o ServerAliveCountMax=3 -o BatchMode=yes " +
		"-J ec2-user@bastion,10.0.0.2 -L 127.0.0.1:15432:db.internal:5432 -L [::1]:16379:[fd00::1]:6379 -- admin@10.0.1.10"
	specs := d.Preview()
	if len(specs) != 1 {
		t.Fatalf("spec は1つ: %d", len(specs))
	}
	if got := strings.Join(specs[0].Args, " "); got != want {
		t.Errorf("args =\n%s\nwant\n%s", got, want)
	}
	if specs[0].Path != "/usr/bin/ssh" || specs[0].Tunnel != "dev.db" {
		t.Errorf("spec = %+v", specs[0])
	}
	wantPorts := []driver.Listen{{Addr: "127.0.0.1", Port: 15432}, {Addr: "::1", Port: 16379}}
	if !reflect.DeepEqual(specs[0].Ports, wantPorts) {
		t.Errorf("ports = %+v", specs[0].Ports)
	}
	prepared, err := d.Prepare(context.Background())
	if err != nil || !reflect.DeepEqual(prepared, specs) {
		t.Errorf("Prepare は Preview と同じ: %+v, %v", prepared, err)
	}
}

func TestArgsNoJumpAndKeepalive(t *testing.T) {
	d := New(Options{
		Tunnel: "web", Bin: "ssh",
		Route:     config.Route{Dest: "app1"},
		Forwards:  []config.Forward{{Type: config.ForwardLocal, Bind: "127.0.0.1", Port: 8080, DestHost: "localhost", DestPort: 80}},
		Keepalive: 1500 * time.Millisecond,
	})
	got := strings.Join(d.Preview()[0].Args, " ")
	if strings.Contains(got, "-J") || !strings.Contains(got, "ServerAliveInterval=2") || !strings.HasSuffix(got, " -- app1") {
		t.Errorf("args = %s", got)
	}
}

func TestConfigFile(t *testing.T) {
	d := New(Options{
		Tunnel: "dev.db", Bin: "ssh.exe",
		Route:      config.Route{Dest: "admin@ap", Jumps: []string{"bastion"}},
		Forwards:   []config.Forward{{Type: config.ForwardLocal, Bind: "127.0.0.1", Port: 15432, DestHost: "db", DestPort: 5432}},
		Keepalive:  30 * time.Second,
		ConfigFile: "/x/ssh_config",
	})
	got := strings.Join(d.Preview()[0].Args, " ")
	if !strings.Contains(got, `-o BatchMode=yes -F /x/ssh_config -J bastion -L 127.0.0.1:15432:db:5432`) {
		t.Errorf("-F は BatchMode の直後、-J の前: %s", got)
	}
}

func TestArgsRemoteAndDynamic(t *testing.T) {
	d := New(Options{
		Tunnel: "t", Bin: "ssh", Route: config.Route{Dest: "h"}, Keepalive: 30 * time.Second,
		Forwards: []config.Forward{
			{Type: config.ForwardLocal, Bind: "127.0.0.1", Port: 15432, DestHost: "db", DestPort: 5432},
			{Type: config.ForwardRemote, Bind: "", Port: 8080, DestHost: "localhost", DestPort: 3000},
			{Type: config.ForwardRemote, Bind: "0.0.0.0", Port: 8081, DestHost: "::1", DestPort: 3001},
			{Type: config.ForwardDynamic, Bind: "127.0.0.1", Port: 1080},
		},
	})
	sp := d.Preview()[0]
	want := "-L 127.0.0.1:15432:db:5432 -R 8080:localhost:3000 -R 0.0.0.0:8081:[::1]:3001 -D 127.0.0.1:1080 -- h"
	if got := strings.Join(sp.Args, " "); !strings.HasSuffix(got, want) {
		t.Errorf("args = %s\nwant suffix %s", got, want)
	}
	wantPorts := []driver.Listen{{Addr: "127.0.0.1", Port: 15432}, {Addr: "127.0.0.1", Port: 1080}}
	if !reflect.DeepEqual(sp.Ports, wantPorts) {
		t.Errorf("ports = %+v", sp.Ports)
	}
	wantRemote := []driver.Listen{{Addr: "", Port: 8080}, {Addr: "0.0.0.0", Port: 8081}}
	if !reflect.DeepEqual(sp.Remote, wantRemote) {
		t.Errorf("remote = %+v", sp.Remote)
	}
}
