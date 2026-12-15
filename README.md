# t11n panel

Panel quản lý VPS Linux cá nhân: giám sát hệ thống, quản lý runtime (Node, Python, Go, Rust, PHP, Bun, Deno), và sắp tới là app, website, database, Docker.

## Cài trên VPS (1 lệnh)

Ubuntu 22.04/24.04 hoặc Debian 12/13, amd64/arm64, chạy với quyền root:

```bash
# Repo đang private: cần token GitHub có quyền đọc repo (fine-grained: Contents read-only)
export GH_TOKEN=ghp_xxx
curl -fsSL -H "Authorization: Bearer $GH_TOKEN" \
  https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/install.sh \
  | sudo GH_TOKEN="$GH_TOKEN" bash
```

Script in ra URL (`https://IP:PORT/<entrance>`), user `admin` và mật khẩu ban đầu. Chạy lại cùng lệnh để **nâng cấp**: config, database và runtime đã cài được giữ nguyên.

Các tùy chọn (biến môi trường): `T11N_VERSION=v0.1.0`, `T11N_PORT=28443`, `T11N_BINARY=/path/t11n` (cài từ file có sẵn, không tải), `T11N_NO_TOOLS=1`.

Đổi mật khẩu:

```bash
sudo -u t11n t11n passwd -config /etc/t11n/config.json admin
```

## Kiến trúc

```
Vue SPA ──HTTPS──► t11n panel  (user t11n, systemd hardening, chỉ ghi được /var/lib/t11n)
                        │  Unix socket /run/t11n/agent.sock (kernel kiểm tra uid qua SO_PEERCRED)
                        ▼
                   t11n agent  (root; chỉ chạy các op đã đăng ký, tham số được validate)
                        │
        mise · uv · rustup · apt (sury PHP) · systemd · nginx …
```

- **Một binary** `t11n` (Go, tĩnh, `CGO_ENABLED=0`) chứa cả panel, agent và SPA (nhúng bằng `go:embed`).
- Panel **không phụ thuộc** runtime nào nó quản lý: gỡ Python/Node/PHP qua panel không làm hỏng panel.
- Runtime cài vào `/opt/t11n/runtimes`, không đổi PATH hệ thống.

| Runtime | Cách cài | Lý do |
|---|---|---|
| Node, Go, Bun, Deno | mise | binary prebuilt |
| Python | uv | python-build-standalone, cài trong vài giây |
| Rust | rustup | chuẩn chính thức |
| PHP | apt (Ondřej Surý) | nhiều bản `phpX.Y-fpm` song song; mise phải compile PHP |

### Bảo mật

- Port ngẫu nhiên và **entrance path** bí mật: chưa vào `/<entrance>` thì mọi request (cả `/api`) trả về 404.
- Mật khẩu hash bằng Argon2id. Session lưu hash SHA-256 của token. Cookie đặt HttpOnly, Secure, SameSite=Strict.
- CSRF token bắt buộc cho mọi request thay đổi dữ liệu. Khóa đăng nhập sau 5 lần sai trong 15 phút (theo IP).
- Agent không bao giờ chạy chuỗi shell: chỉ dùng `exec` với argv, và version được kiểm tra bằng regex (không cho phép bắt đầu bằng `-`).
- Audit log (`audit_log`) ghi lại mọi thao tác thay đổi hệ thống.
- TLS: lúc cài sẽ tạo chứng chỉ tự ký. TODO: hỗ trợ Let's Encrypt khi có domain.

## Cấu trúc thư mục

```
cmd/t11n/            main: subcommand panel | agent | passwd | version
internal/agent/      giao thức socket, server (root), client, danh sách op
internal/runtime/    RuntimeProvider: mise, uv, rustup, apt-php
internal/api/        HTTP router, middleware (entrance, session, CSRF), handlers
internal/auth/       argon2id, session store, rate limiter
internal/tasks/      tác vụ chạy nền + stream log qua SSE
internal/sysinfo/    gopsutil
internal/db/         SQLite (modernc, WAL) + migrations
internal/webui/      go:embed cho frontend đã build
frontend/            Vue 3 + Vite + TypeScript + Naive UI
deploy/install.sh    script cài / nâng cấp
.github/workflows/   ci (vet, test, build) · release (tag v* → binary + SHA256SUMS)
```

## Phát triển

Cần Go 1.27+, Node 22+ và pnpm.

```bash
mkdir -p dev && cat > dev/config.json <<EOF
{"listen":"127.0.0.1:28443","entrance":"","secure_cookie":false,
 "data_dir":"$PWD/dev/data","agent_socket":"$PWD/dev/agent.sock","panel_uid":-1,
 "tools_dir":"$HOME/.local/bin","runtimes_dir":"$PWD/dev/runtimes"}
EOF
make web          # build SPA lần đầu (go:embed cần dist)
make dev-agent    # terminal 1
make dev-panel    # terminal 2 — mật khẩu admin ở dev/data/initial-admin-password
make dev-web      # terminal 3 — http://localhost:5173 (proxy /api → :28443)
```

`panel_uid: -1` tắt bước kiểm tra peer uid. Chỉ dùng khi dev; trên macOS không có `SO_PEERCRED`.

## Phát hành

```bash
git tag v0.1.0 && git push origin v0.1.0   # GitHub Actions build amd64 + arm64 và tạo release
```

## Lộ trình

1. ✅ Dashboard, runtime manager
2. App manager: systemd unit theo template, env, log qua journald, start/stop
3. Website: Nginx reverse proxy / PHP-FPM pool, Let's Encrypt
4. Deploy từ Git + webhook + rollback (`releases/` + symlink `current`)
5. Web terminal, file manager, firewall, cron
6. Database (MySQL/PostgreSQL/Redis), Docker, backup S3
