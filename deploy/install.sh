#!/usr/bin/env bash
# t11n panel installer / upgrader. Re-running it upgrades in place and keeps
# the config, database and installed runtimes.
#
#   curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/install.sh | sudo bash
#
# Options (environment variables, placed after sudo):
#   GH_TOKEN        optional GitHub token (only for a private fork / API rate limits)
#   T11N_VERSION    release tag to install (default: latest)
#   T11N_BINARY     path to a local t11n binary: skips the download
#   T11N_PORT       panel port on first install (default: random 20000-60000)
#   T11N_NO_TOOLS=1 skip installing mise / uv / rustup / the PHP repository
#   T11N_MINIMAL=1  skip the server components (nginx, ufw, git, cron, …)
set -euo pipefail

REPO="${T11N_REPO:-t11n-dev/t11n-panel}"
BIN=/usr/local/bin/t11n
ETC=/etc/t11n
DATA=/var/lib/t11n
OPT=/opt/t11n
USER_NAME=t11n

c_info()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
c_warn()  { printf '\033[1;33m!!\033[0m %s\n' "$*" >&2; }
die()     { printf '\033[1;31mxx\033[0m %s\n' "$*" >&2; exit 1; }

# ---------------------------------------------------------------- checks
[ "$(id -u)" -eq 0 ] || die "run as root (pipe into: sudo bash)"
[ "$(uname -s)" = Linux ] || die "Linux only"
command -v systemctl >/dev/null || die "systemd is required"

case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported CPU: $(uname -m)" ;;
esac

. /etc/os-release
case "${ID:-}" in
  ubuntu|debian) APT=1 ;;
  *) APT=0; c_warn "$PRETTY_NAME is not tested; supported: Ubuntu 22.04/24.04, Debian 12/13" ;;
esac

UPGRADE=0
[ -f "$ETC/config.json" ] && UPGRADE=1

# ---------------------------------------------------------------- packages
if [ "$APT" = 1 ]; then
  c_info "Installing base packages"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq curl ca-certificates openssl tar jq gnupg >/dev/null
  if [ "${T11N_MINIMAL:-0}" != 1 ]; then
    # Everything the panel drives: web server, firewall, scheduler, deploys, archives.
    c_info "Installing server components (nginx, ufw, cron, git, zip, sqlite3, rsync, htop)"
    apt-get install -y -qq nginx ufw cron git unzip zip sqlite3 rsync htop acl logrotate >/dev/null
    systemctl enable -q --now nginx cron 2>/dev/null || true
  fi
else
  for b in curl openssl tar jq; do command -v $b >/dev/null || die "missing $b"; done
fi

# ---------------------------------------------------------------- binary
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

gh_curl() {
  local auth=()
  [ -n "${GH_TOKEN:-}" ] && auth=(-H "Authorization: Bearer $GH_TOKEN")
  curl -fsSL --retry 3 "${auth[@]}" -H "X-GitHub-Api-Version: 2022-11-28" "$@"
}

download_release() {
  local rel_url asset tar sums
  if [ -n "${T11N_VERSION:-}" ]; then
    rel_url="https://api.github.com/repos/$REPO/releases/tags/$T11N_VERSION"
  else
    rel_url="https://api.github.com/repos/$REPO/releases/latest"
  fi
  c_info "Fetching release info from $REPO"
  gh_curl -H "Accept: application/vnd.github+json" "$rel_url" -o "$TMP/release.json" \
    || die "cannot read release info from $REPO"
  TAG=$(jq -r .tag_name "$TMP/release.json")
  tar="t11n-linux-$ARCH.tar.gz"
  for f in "$tar" SHA256SUMS; do
    asset=$(jq -r --arg n "$f" '.assets[] | select(.name == $n) | .url' "$TMP/release.json")
    [ -n "$asset" ] && [ "$asset" != null ] || die "asset $f missing in release $TAG"
    gh_curl -H "Accept: application/octet-stream" "$asset" -o "$TMP/$f"
  done
  (cd "$TMP" && grep " $tar\$" SHA256SUMS | sha256sum -c --quiet -) || die "checksum mismatch"
  tar -xzf "$TMP/$tar" -C "$TMP"
  install -m 0755 "$TMP/t11n" "$BIN.new"
}

if [ -n "${T11N_BINARY:-}" ]; then
  [ -f "$T11N_BINARY" ] || die "T11N_BINARY not found: $T11N_BINARY"
  install -m 0755 "$T11N_BINARY" "$BIN.new"
  TAG=local
else
  download_release
fi
mv -f "$BIN.new" "$BIN"
c_info "Installed $BIN ($("$BIN" version))"

# ---------------------------------------------------------------- user & dirs
if ! id "$USER_NAME" >/dev/null 2>&1; then
  useradd --system --home-dir "$DATA" --shell /usr/sbin/nologin "$USER_NAME"
fi
PANEL_UID=$(id -u "$USER_NAME")
PANEL_GID=$(id -g "$USER_NAME")

install -d -m 0750 -o root -g "$USER_NAME" "$ETC" "$ETC/tls"
install -d -m 0700 -o "$USER_NAME" -g "$USER_NAME" "$DATA"
install -d -m 0755 "$OPT" "$OPT/bin" "$OPT/runtimes"

# ---------------------------------------------------------------- tools
install_tools() {
  if [ "$APT" = 1 ]; then
    c_info "Installing build tools (C compiler for Rust, native npm/pip modules)"
    apt-get install -y -qq build-essential pkg-config >/dev/null
  fi
  if [ ! -x "$OPT/bin/mise" ]; then
    c_info "Installing mise (node, go, bun, deno)"
    curl -fsSL https://mise.run | MISE_INSTALL_PATH="$OPT/bin/mise" sh >/dev/null 2>&1
  fi
  if [ ! -x "$OPT/bin/uv" ]; then
    c_info "Installing uv (python)"
    curl -fsSL https://astral.sh/uv/install.sh \
      | env UV_INSTALL_DIR="$OPT/bin" UV_NO_MODIFY_PATH=1 sh >/dev/null 2>&1
  fi
  if [ ! -x "$OPT/runtimes/rust/cargo/bin/rustup" ]; then
    c_info "Installing rustup (rust)"
    curl -fsSL https://sh.rustup.rs | env RUSTUP_HOME="$OPT/runtimes/rust/rustup" \
      CARGO_HOME="$OPT/runtimes/rust/cargo" sh -s -- -y --no-modify-path --default-toolchain none >/dev/null 2>&1
  fi
  if [ "$APT" = 1 ] && ! grep -rqsE 'ondrej|sury' /etc/apt/sources.list.d/; then
    c_info "Adding PHP repository (Ondřej Surý)"
    if [ "$ID" = ubuntu ]; then
      apt-get install -y -qq software-properties-common >/dev/null
      add-apt-repository -y ppa:ondrej/php >/dev/null
    else
      curl -fsSL https://packages.sury.org/debsuryorg-archive-keyring.deb -o "$TMP/sury.deb"
      dpkg -i "$TMP/sury.deb" >/dev/null
      echo "deb [signed-by=/usr/share/keyrings/debsuryorg-archive-keyring.gpg] https://packages.sury.org/php/ $VERSION_CODENAME main" \
        > /etc/apt/sources.list.d/sury-php.list
    fi
    apt-get update -qq
  fi
}
[ "${T11N_NO_TOOLS:-0}" = 1 ] || install_tools

# ---------------------------------------------------------------- config
SERVER_IP=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<NF;i++) if($i=="src"){print $(i+1); exit}}')
SERVER_IP=${SERVER_IP:-127.0.0.1}

if [ "$UPGRADE" = 0 ]; then
  PORT=${T11N_PORT:-$(shuf -i 20000-60000 -n 1)}
  ENTRANCE=$(openssl rand -hex 8)

  c_info "Generating self-signed TLS certificate"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 3650 \
    -subj "/CN=t11n-panel" -addext "subjectAltName=IP:$SERVER_IP,DNS:localhost" \
    -keyout "$ETC/tls/panel.key" -out "$ETC/tls/panel.crt" 2>/dev/null
  chown root:"$USER_NAME" "$ETC/tls/panel.key" "$ETC/tls/panel.crt"
  chmod 0640 "$ETC/tls/panel.key"

  umask 027
  jq -n --arg listen ":$PORT" --arg entrance "$ENTRANCE" \
    --argjson uid "$PANEL_UID" --argjson gid "$PANEL_GID" \
    --arg data "$DATA" --arg tools "$OPT/bin" --arg runtimes "$OPT/runtimes" \
    '{listen:$listen, entrance:$entrance, tls_cert:"/etc/t11n/tls/panel.crt", tls_key:"/etc/t11n/tls/panel.key",
      secure_cookie:true, data_dir:$data, agent_socket:"/run/t11n/agent.sock",
      panel_uid:$uid, panel_gid:$gid, tools_dir:$tools, runtimes_dir:$runtimes}' > "$ETC/config.json"
  chown root:"$USER_NAME" "$ETC/config.json"
  chmod 0640 "$ETC/config.json"
fi
PORT=$(jq -r '.listen' "$ETC/config.json" | sed 's/.*://')
ENTRANCE=$(jq -r '.entrance' "$ETC/config.json")

# ---------------------------------------------------------------- systemd
cat > /etc/systemd/system/t11n-agent.service <<'EOF'
[Unit]
Description=t11n panel agent (privileged)
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/t11n agent -config /etc/t11n/config.json
Environment=GOMEMLIMIT=64MiB
Restart=always
RestartSec=2
RuntimeDirectory=t11n
RuntimeDirectoryMode=0750
RuntimeDirectoryPreserve=yes

[Install]
WantedBy=multi-user.target
EOF

cat > /etc/systemd/system/t11n-panel.service <<'EOF'
[Unit]
Description=t11n panel (web)
After=network-online.target t11n-agent.service
Wants=network-online.target t11n-agent.service

[Service]
User=t11n
Group=t11n
ExecStart=/usr/local/bin/t11n panel -config /etc/t11n/config.json
Restart=always
RestartSec=2
# Small footprint on small VPS: soft Go heap limit + hard cgroup ceiling.
Environment=GOMEMLIMIT=96MiB
MemoryHigh=192M
MemoryMax=320M
# Hardening: the web process is unprivileged and may only write its data dir.
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
LockPersonality=yes
CapabilityBoundingSet=
ReadWritePaths=/var/lib/t11n

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable -q t11n-agent t11n-panel
systemctl restart t11n-agent
sleep 1
systemctl restart t11n-panel

if command -v ufw >/dev/null; then
  # Pre-allow SSH, HTTP(S) and the panel so turning the firewall on later never locks you out.
  for p in $(ss -Htlnp 2>/dev/null | awk '/sshd/ {n=split($4,a,":"); print a[n]}' | sort -u) 22; do
    ufw allow "$p/tcp" >/dev/null 2>&1 || true
  done
  ufw allow 80/tcp >/dev/null 2>&1 || true
  ufw allow 443/tcp >/dev/null 2>&1 || true
  ufw allow "$PORT/tcp" >/dev/null 2>&1 && c_info "ufw: allowed SSH, 80, 443 and panel port $PORT"
fi

# ---------------------------------------------------------------- summary
for _ in $(seq 1 20); do
  systemctl is-active -q t11n-panel && break
  sleep 0.5
done
systemctl is-active -q t11n-panel || { journalctl -u t11n-panel -n 30 --no-pager; die "panel failed to start"; }
if [ "$UPGRADE" = 0 ]; then
  for _ in $(seq 1 20); do [ -f "$DATA/initial-admin-password" ] && break; sleep 0.5; done
fi

PUBLIC_IP=$(curl -4 -fsS --max-time 4 https://api.ipify.org 2>/dev/null || true)
case "$PUBLIC_IP" in *[!0-9.]*|"") PUBLIC_IP=$SERVER_IP ;; esac

B=$'\033[1m'; G=$'\033[1;32m'; C=$'\033[1;36m'; D=$'\033[2m'; R=$'\033[0m'
echo
printf '%s\n' "${G}  ╭──────────────────────────────────────────────────────────────╮${R}"
printf '%s\n' "${G}  │${R}  ${B}t11n panel $TAG is ready${R}"
printf '%s\n' "${G}  ╰──────────────────────────────────────────────────────────────╯${R}"
echo
printf '  %-10s %s\n' "URL:" "${C}https://$PUBLIC_IP:$PORT/$ENTRANCE${R}"
[ "$PUBLIC_IP" != "$SERVER_IP" ] && printf '  %-10s %s\n' "LAN URL:" "https://$SERVER_IP:$PORT/$ENTRANCE"
printf '  %-10s %s\n' "Port:" "$PORT"
if [ -f "$DATA/initial-admin-password" ]; then
  printf '  %-10s %s\n' "Username:" "${B}admin${R}"
  printf '  %-10s %s\n' "Password:" "${B}$(cat "$DATA/initial-admin-password")${R}"
else
  printf '  %-10s %s\n' "Username:" "admin ${D}(password unchanged)${R}"
fi
echo
echo "  ${D}• Change the password after the first login (top-right menu → Change password)."
echo "  • Show this again:        sudo t11n info"
echo "  • Reset the password:     sudo -u $USER_NAME $BIN passwd -config $ETC/config.json admin"
echo "  • The certificate is self-signed: your browser warns once."
echo "  • Cloud firewall / NAT?   open TCP $PORT in your provider's dashboard.${R}"
echo
