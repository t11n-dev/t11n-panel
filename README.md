# t11n panel

A lightweight control panel for a personal Linux VPS: system monitoring, language runtime management (Node.js, Python, Go, Rust, PHP, Bun, Deno), and — on the roadmap — apps, websites, databases and Docker.

UI language: English by default, Vietnamese available (switch in the header).

## Install (one command)

Ubuntu 22.04/24.04 or Debian 12/13, amd64 or arm64, as root:

```bash
curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/install.sh | sudo bash
```

The script prints the panel URL (`https://IP:PORT/<entrance>`), the user `admin` and its initial password. Run the same command again to **upgrade**: config, database and installed runtimes are kept.

Options (environment variables, put them after `sudo`, e.g. `| sudo T11N_PORT=28443 bash`):

| Variable | Meaning |
|---|---|
| `T11N_VERSION=v0.1.0` | install a specific release (default: latest) |
| `T11N_PORT=28443` | panel port on first install (default: random 20000–60000) |
| `T11N_BINARY=/path/t11n` | install a local binary instead of downloading |
| `T11N_NO_TOOLS=1` | skip installing mise / uv / rustup / the PHP repository |
| `T11N_MINIMAL=1` | skip the server components (nginx, ufw, cron, git, zip, sqlite3, …) |

Show the URL and login again, change a password, or update from the CLI
(updates are also one click in **Settings → Updates**):

```bash
sudo t11n info
sudo -u t11n t11n passwd -config /etc/t11n/config.json admin
```

## Uninstall

```bash
# remove the panel only; apps, websites, databases and backups keep running
curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/uninstall.sh | sudo bash

# remove everything the panel created as well (apps, sites, cron jobs, /srv/apps, /srv/www, backups)
curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/uninstall.sh | sudo T11N_PURGE=1 bash
```

Installed packages (nginx, MariaDB, PostgreSQL, Docker…) are never removed.

## Architecture

```
Vue SPA ──HTTPS──► t11n panel   (user t11n, systemd-hardened, writes only /var/lib/t11n)
                        │  Unix socket /run/t11n/agent.sock (peer uid checked via SO_PEERCRED)
                        ▼
                   t11n agent   (root; runs only registered operations with validated params)
                        │
        mise · uv · rustup · apt (Surý PHP) · systemd · nginx …
```

- **One static binary** `t11n` (Go, `CGO_ENABLED=0`) contains the panel, the agent and the SPA (`go:embed`).
- The panel **depends on none of the runtimes it manages**: removing Python/Node/PHP from the panel can't break it.
- Runtimes live in `/opt/t11n/runtimes`; the system PATH is never modified.

| Runtime | Backend | Why |
|---|---|---|
| Node.js, Go, Bun, Deno | mise | prebuilt binaries |
| Python | uv | python-build-standalone, installs in seconds |
| Rust | rustup | the official toolchain manager |
| PHP | apt (Ondřej Surý) | side-by-side `phpX.Y-fpm`; mise would compile PHP from source |

### Security

- Random port + secret **entrance path**: until `/<entrance>` is visited, every request (including `/api`) returns 404.
- Argon2id password hashing; only SHA-256 hashes of session tokens are stored; cookies are HttpOnly, Secure, SameSite=Strict.
- CSRF token required on every state-changing request; login lockout after 5 failures in 15 minutes per IP.
- The agent never runs a shell string: `exec` with an argv slice only, versions validated by regex (cannot start with `-`).
- Audit log (`audit_log` table) for every state-changing action.
- TLS: self-signed certificate at install time. TODO: Let's Encrypt once a domain is set.

## Layout

```
cmd/t11n/            entry point: panel | agent | passwd | version
internal/agent/      socket protocol, root server, client, operation allowlist
internal/runtime/    RuntimeProvider: mise, uv, rustup, apt-php
internal/api/        HTTP router, middleware (entrance, session, CSRF), handlers
internal/auth/       argon2id, session store, rate limiter
internal/tasks/      background jobs + log streaming over SSE
internal/sysinfo/    gopsutil
internal/db/         SQLite (modernc, WAL) + migrations
internal/webui/      go:embed of the built frontend
frontend/            Vue 3 + Vite + TypeScript + Naive UI (i18n in src/i18n.ts)
deploy/install.sh    installer / upgrader
.github/workflows/   ci (vet, test, build) · release (tag v* → binaries + SHA256SUMS)
```

## Development

Requires Go 1.27+, Node 22+ and pnpm.

```bash
mkdir -p dev && cat > dev/config.json <<EOF
{"listen":"127.0.0.1:28443","entrance":"","secure_cookie":false,
 "data_dir":"$PWD/dev/data","agent_socket":"$PWD/dev/agent.sock","panel_uid":-1,
 "tools_dir":"$HOME/.local/bin","runtimes_dir":"$PWD/dev/runtimes"}
EOF
make web          # build the SPA once (go:embed needs dist)
make dev-agent    # terminal 1
make dev-panel    # terminal 2 — admin password in dev/data/initial-admin-password
make dev-web      # terminal 3 — http://localhost:5173 (proxies /api → :28443)
```

`panel_uid: -1` disables the peer uid check — development only (macOS has no `SO_PEERCRED`).

## Release

```bash
git tag v0.1.1 && git push origin v0.1.1   # GitHub Actions builds amd64 + arm64 and publishes the release
```

## Features

- **Dashboard**: live CPU, memory, network and disk I/O (sampled only while someone is watching)
- **Applications**: Git deploys with build step, releases + one-click rollback, push webhooks, deploy keys, env vars, live logs, memory/CPU limits — each app is a hardened systemd unit with its own user
- **Websites**: nginx reverse proxy, static or PHP-FPM (per-site pool), automatic Let's Encrypt with renewal
- **Databases**: MariaDB, PostgreSQL, Redis — databases, users, passwords
- **Docker**: containers, images, Compose stacks with an in-browser editor
- **Runtimes**: Node, Bun, Deno, Python, Go, Rust, PHP — several versions side by side
- **Files**: two-pane file manager with code editor, drag-and-drop upload, zip/tar, permissions, copy/move
- **Terminal**: multi-tab root terminal (xterm.js) that survives page navigation
- **Services, processes, ports, firewall (ufw), cron jobs, backups (local + S3)**
- **Security**: secret entrance path, Argon2id, TOTP 2FA, CSRF, login rate limit, audit log, privilege-separated agent
- **One-click self-update** with SHA-256 verification
