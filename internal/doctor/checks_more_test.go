package doctor

import (
	"runtime"
	"testing"
)

func TestAllItems(t *testing.T) {
	h := newHost(nil, map[string]string{"ssh": "/usr/bin/ssh"}, fakeRunner{
		"/usr/bin/ssh -V":       "OpenSSH_9\n",
		"/usr/bin/ssh -G -- ap": "user u\nidentityfile ~/.ssh/id_ed25519\n",
	})
	rs := runDoctor(h, loadConfig(t, sshYAML), nil, closed)
	want := []string{
		"runtime environment", "ssh", "local port conflicts", "ssh config", "key files (IdentityFile)", "missing hosts entries",
	}
	if len(rs) != len(want) {
		t.Fatalf("項目の数 = %d", len(rs))
	}
	for i, w := range want {
		if rs[i].Title != w {
			t.Errorf("%d 番目 = %q, want %q", i+1, rs[i].Title, w)
		}
	}
}

func TestIdentityFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("パス区切りが異なるため Unix 系でのみ確認する")
	}
	cfg := loadConfig(t, "hosts:\n  b: { host: bastion, user: ec2-user }\ntunnels:\n  db: { via: b, forwards: [\"15432:db:5432\"] }\n  web: { host: app1, forwards: [\"18080:l:80\"] }\n")
	h := newHost(map[string]string{"/home/u/.ssh/id_ed25519": ""}, map[string]string{"ssh": "/usr/bin/ssh"}, fakeRunner{
		"/usr/bin/ssh -V":                     "OpenSSH_9\n",
		"/usr/bin/ssh -G -- ec2-user@bastion": "identityfile ~/.ssh/id_rsa\nidentityfile ~/.ssh/id_ed25519\n",
		"/usr/bin/ssh -G -- app1":             "identityfile ~/.ssh/id_rsa\n",
	})
	r := find(t, runDoctor(h, cfg, nil, closed), "key files (IdentityFile)")
	if r.Level != Warn || !hasLine(r, "db: /home/u/.ssh/id_ed25519") || !hasLine(r, "web: no key files found") {
		t.Errorf("IdentityFile = %+v", r)
	}
}

func TestHostsCheck(t *testing.T) {
	cfg := loadConfig(t, "tunnels:\n  web: { host: app1, hostname: app.local, forwards: [\"18080:l:80\"] }\n")
	run := fakeRunner{"/usr/bin/ssh -V": "OpenSSH\n", "/usr/bin/ssh -G -- app1": ""}
	paths := map[string]string{"ssh": "/usr/bin/ssh"}
	h := newHost(map[string]string{"/etc/hosts": "127.0.0.1 localhost\n"}, paths, run)
	r := find(t, runDoctor(h, cfg, nil, closed), "missing hosts entries")
	if r.Level != Warn || !hasLine(r, "\"127.0.0.1 app.local\" is missing from /etc/hosts") {
		t.Errorf("hosts = %+v", r)
	}
	h = newHost(map[string]string{"/etc/hosts": "127.0.0.1 localhost app.local\n"}, paths, run)
	if r := find(t, runDoctor(h, cfg, nil, closed), "missing hosts entries"); r.Level != OK || !hasLine(r, "app.local: configured") {
		t.Errorf("設定済み = %+v", r)
	}
	if r := find(t, runDoctor(h, loadConfig(t, sshYAML), nil, closed), "missing hosts entries"); r.Level != NA {
		t.Errorf("hostname が無ければ対象外: %+v", r)
	}
}
