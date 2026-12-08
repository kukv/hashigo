# hashigo

<p align="center"><img src="docs/assets/hashigo_2.png" width="420" alt="hashigo"></p>

[日本語](README.ja.md)

A CLI that starts, stops, and monitors YAML-defined port forwards through multi-hop SSH
bastions.

hashigo (梯子, "ladder") climbs bastion after bastion for you. It does not implement SSH
itself: it runs your `ssh` as a child process with the right `-J` and `-L` options, so
`~/.ssh/config`, `ProxyJump`, `ssh-agent` and your keys keep working as they are. On
WSL it runs as the Linux build. To use the keys on the Windows side, run `hashigo.exe`
from WSL.

> **Status: stabilization.** Reconnecting, health checks, `status`, `doctor` and native
> Windows are supported. The manual acceptance
> steps for real machines are in [docs/acceptance.md](docs/acceptance.md).

## Requirements

- OpenSSH: `ssh` (on Windows, the Windows OpenSSH `ssh.exe`)
- Keys that work without a prompt — an agent or an unencrypted key. hashigo runs `ssh`
  with `BatchMode=yes`, so it cannot answer a passphrase or host key prompt. Connect once
  with plain `ssh <host>` to record the host key first.
- On WSL: hashigo runs as the Linux build and uses the Linux `ssh`. To use the
  keys on the Windows side, run `hashigo.exe` from WSL through
  interop (`hashigo.exe up <target>`). The Linux `hashigo` does not hand work over to
  `hashigo.exe`. Even with NAT networking, Windows apps reach the ports the Linux build
  listens on at `127.0.0.1` through WSL's `localhostForwarding` (on by default).

## Install

### mise

[mise](https://mise.jdx.dev/) installs the released binary from GitHub Releases:

    mise use -g github:kukv/hashigo@latest

### Manual download

Grab the archive for your platform from the
[releases page](https://github.com/kukv/hashigo/releases), extract it, and put
`hashigo` somewhere on your `PATH`:

    tar xzf hashigo_<version>_linux_amd64.tar.gz
    install -m 0755 hashigo ~/.local/bin/

On Windows, unzip the archive and place `hashigo.exe` in a directory on `PATH`.

`checksums.txt` is published alongside the archives:

    sha256sum -c checksums.txt --ignore-missing

### go install

    go install github.com/kukv/hashigo/cmd/hashigo@latest

### Build from source

    git clone https://github.com/kukv/hashigo.git
    cd hashigo
    make build   # bin/hashigo

### Shell completion

`hashigo completion <shell>` prints a completion script. Besides subcommands and flags, it completes the targets of `up` / `cmd` / `down` / `logs` / `status` / `doctor` (`env.name`, environment names, group names, and top-level tunnel names) from the config file. It reads the file given by `--config` if present. When the config file cannot be read, no targets are suggested.

    # bash (requires bash-completion)
    echo 'source <(hashigo completion bash)' >> ~/.bashrc
    # zsh (compinit must be enabled)
    echo 'source <(hashigo completion zsh)' >> ~/.zshrc
    # fish
    hashigo completion fish > ~/.config/fish/completions/hashigo.fish
    # PowerShell
    Add-Content $PROFILE 'hashigo completion powershell | Out-String | Invoke-Expression'

## Configuration

hashigo reads the first file it finds:

1. `--config <path>`
2. `hashigo.yaml` in the current directory
3. `$XDG_CONFIG_HOME/hashigo/config.yaml`, or `~/.config/hashigo/config.yaml` when that
   is unset (on Windows, `%USERPROFILE%\.config\hashigo\config.yaml`)

`language` (`en` or `ja`) sets the display language. It is only allowed at the top level of the
main config file, not in included files. When it is omitted, hashigo uses the first of
`LC_ALL`, `LC_MESSAGES` and `LANG` that is set. If none is set, the OS language setting (macOS / Windows) is used, and
English if that cannot be determined.

```yaml
language: en                         # optional: en or ja; must be at the top level of the main file
hosts:
  bastion: { host: bastion.example.com, user: ec2-user }
  inner:   { host: 10.0.1.10, user: admin, via: bastion }   # chain hops with via

tunnels:
  prod-db:
    via: inner                       # ssh -J ec2-user@bastion.example.com admin@10.0.1.10
    forwards:
      - 15432:db.internal:5432       # local-port:remote-host:remote-port
      - { local: "127.0.0.1:16379", remote: "redis.internal:6379" }
  web:
    host: app1                       # an alias from ~/.ssh/config works too
    forwards:
      - "8080:localhost:80"
      - { type: remote, remote: 9000, local: "localhost:3000" }   # -R: server 9000 -> local 3000
      - { type: dynamic, local: 1080 }                            # -D: SOCKS proxy on 127.0.0.1:1080

groups:
  prod: [prod-db, web]
```

Several environments go under `environments`. Names are referred to as `env.name`, and
`via` inside an environment looks in the same environment first, then at the top level:

```yaml
environments:
  dev:
    hosts:
      bastion: { host: dev-bastion.example.com, user: ec2-user }
    tunnels:
      db: { via: bastion, forwards: ["15432:dev-db.internal:5432"] }
  prod:
    protected: true                  # up asks before starting
    hosts:
      bastion: { host: prod-bastion.example.com, user: ec2-user }
    tunnels:
      db: { via: bastion, forwards: ["25432:prod-db.internal:5432"] }

groups:
  all-db: [dev.db, prod.db]
```

| Key | Where | Meaning |
|---|---|---|
| `include` | top level | Other files to merge, relative to the including file |
| `defaults` | top level | `ssh` (`auto` / `ssh` / `ssh.exe` / a path), `ssh_config` (`auto` / a path), `keepalive` (default `30s`), `reconnect` (default `true`); inherited by the levels below |
| `hosts.<name>` | top level, environment | `host` (required), `user`, `via` |
| `tunnels.<name>` | top level, environment | `via` or `host` (one of them), `forwards`, `hostname`, `keepalive`, `ssh`, `ssh_config`, `type` (only `ssh`; optional) |
| `groups.<name>` | top level | A list of `env.name`, environment names or top-level tunnel names |
| `environments.<name>` | top level | `protected`, `hosts`, `tunnels`, and settings inherited by its tunnels |

The short form is always `-L`. The detailed form takes `type: local` (default), `remote` or
`dynamic`. `local` always means this machine and `remote` the server, whatever the `type`:
with `type: remote`, `remote` is the listen port (`8080` or `addr:8080`) and `local` the
target (`host:port`); with `type: dynamic`, only `local` (the listen side) is allowed.
A `remote` listen address other than loopback needs `GatewayPorts` on the server. hashigo
does not check remote listen ports, and `status` shows them as `R:8080`.

Forwards listen on `127.0.0.1` unless you give an address. `hashigo validate` reports
every problem with `file:line:col`: unknown keys, missing references, `via` cycles, and
local ports used twice across all environments.

Keep a `hashigo.yaml` with real host names out of shared repositories.

## Usage

```sh
hashigo validate                 # check the configuration
hashigo cmd prod-db              # print the ssh commands hashigo would run
hashigo up prod-db               # start the tunnels; Ctrl-C stops them all
hashigo up dev                   # every tunnel of an environment
hashigo up dev prod              # several at once
hashigo up dev.db                # one tunnel of an environment
hashigo up all-db --yes          # skip the confirmation for protected environments
hashigo up -d dev                # start in the background
hashigo logs -f dev              # follow the output of a background up
hashigo down dev                 # stop the background up that runs dev (all of them without a target)
hashigo status                   # show the state (exit code 0 when everything is up)
hashigo doctor                   # check the environment and the configuration
hashigo version
```

A target is matched as `env.name`, then an environment, then a group, then a top-level
tunnel. Every command takes `--config <path>`.

`up` runs in the foreground. It refuses to start when a local port is already in use and
names who uses it — another `hashigo up` or a process outside hashigo. When a tunnel drops,
it reconnects after 1s, 2s, 4s … up to 60s (not at all with `reconnect: false`). Every 10
seconds it checks that the local ports accept connections and reports `unhealthy` when they
do not. Ctrl-C, SIGTERM or closing the terminal stops every
process it started.

`up -d` runs the pre-start checks (the protected confirmation and the port check), starts
hashigo again in the background, prints its pid and log file, and returns. Closing the
terminal does not stop it. Each background `up` writes its own log
(`~/.local/state/hashigo/log/<pid>.log`, `%LOCALAPPDATA%\hashigo\log\<pid>.log` on
Windows). Logs are not rotated and `down` keeps them; the next `up -d` deletes logs of
finished runs that were not written to for 7 days. `down` stops every background `up` that
runs one of the given tunnels, as a whole (other tunnels of the same `up` stop too); it
never stops a foreground `up`. `logs` prints the log of running background `up`s, and `-f`
follows it until the `up` ends or Ctrl-C. Read the logs of finished runs from the directory
above. ssh runs with `BatchMode=yes`, so keep key passphrases in ssh-agent.

`status` shows the state of each tunnel, its reconnect count and its last error, from the
state files that `up` writes (`~/.local/state/hashigo/run/`, `%LOCALAPPDATA%\hashigo\run\`
on Windows) and a TCP check. State files are kept per OS, so `hashigo status` on WSL and
`hashigo.exe status` do not see each other's `up`. `doctor` checks that ssh is
available, and checks port conflicts, the config files actually read, key files and missing hosts entries (for tunnels with `hostname`).

## Roadmap

| Phase | Contents |
|---|---|
| MVP | `validate`, `cmd`, foreground `up`, environments and `include`, WSL `ssh.exe` (mirrored) |
| Stabilization (current) | Reconnect with backoff, health checks, `status`, `doctor`, ECS / EC2 (SSM) forwards, WSL relay mode, `ssh_config` / `aws_config` switching, Windows native |
| WSL simplification | Removed the relay mode and driving Windows binaries from WSL; WSL runs as the Linux build |
| AWS removal | Removed ECS / EC2 (SSM) forwards and the `aws` / `aws_config` settings; hashigo handles SSH tunnels only |
| Background runs | `up -d` / `down` / `logs` |
| Remote and dynamic forwards | `-R` and `-D` forwards |
| Extensions | Shell completion |

The details are in the
[design document](docs/superpowers/specs/2026-10-23-hashigo-design.md).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
