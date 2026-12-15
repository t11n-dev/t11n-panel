#!/usr/bin/env bash
# T11N Panel installer.
#
#   curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/install.sh | sudo bash
#
# It updates the system packages, then installs the panel and nothing else:
# web server, databases, mail, … are chosen in the panel's App Store.
# If the panel is already there it asks: update, reinstall or stop.
#
# Options (environment variables, placed after sudo):
#   T11N_ACTION     update | reinstall | stop: answer for an existing panel
#   T11N_VERSION    release tag to install (default: latest)
#   T11N_BINARY     path to a local t11n binary: skips the download
#   T11N_PORT       panel port on first install (default: random 20000-60000)
#   T11N_SKIP_UPGRADE=1  do not run "apt-get upgrade" first
#   GH_TOKEN        optional GitHub token (only for a private fork / API rate limits)
set -euo pipefail

# Everything runs from main(), called on the last line: an interrupted
# download can never execute half a script.
main() {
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

# ---------------------------------------------------------------- existing panel
# Never read from stdin: with "curl | bash" that is this script.
ask() { # ask <prompt> → REPLY ("" without a terminal)
  REPLY=""
  if { : </dev/tty; } 2>/dev/null; then
    printf '%s' "$1" >/dev/tty
    read -r REPLY </dev/tty || REPLY=""
  fi
}

UPGRADE=0
if [ -f "$ETC/config.json" ] || [ -x "$BIN" ]; then
  OLD=$("$BIN" version 2>/dev/null || echo unknown)
  ACTION=${T11N_ACTION:-}
  if [ -z "$ACTION" ]; then
    echo
    c_warn "T11N Panel is already installed ($OLD)."
    echo "   1) Update     keep settings, websites and data"
    echo "   2) Reinstall  remove the panel and EVERYTHING it installed, then start fresh"
    echo "   3) Stop       change nothing"
    ask "Choose 1, 2 or 3 [3]: "
    case "$REPLY" in 1) ACTION=update ;; 2) ACTION=reinstall ;; *) ACTION=stop ;; esac
  fi
  case "$ACTION" in
    update) [ -f "$ETC/config.json" ] && UPGRADE=1 ;;
    reinstall) ;;
    stop) c_info "Nothing was changed. To choose without a prompt: T11N_ACTION=update or T11N_ACTION=reinstall"; exit 0 ;;
    *) die "T11N_ACTION must be update, reinstall or stop" ;;
  esac
  if [ "$ACTION" = reinstall ]; then
    UNINST=$(mktemp)
    if [ -n "${T11N_UNINSTALLER:-}" ]; then
      cp "$T11N_UNINSTALLER" "$UNINST"
    else
      curl -fsSL "https://raw.githubusercontent.com/$REPO/main/deploy/uninstall.sh" -o "$UNINST" || die "cannot download the uninstaller"
    fi
    # The uninstaller asks for its own confirmation before deleting data.
    bash "$UNINST" || { rm -f "$UNINST"; die "reinstall cancelled"; }
    rm -f "$UNINST"
  fi
fi

# ---------------------------------------------------------------- packages
NEW_PKGS=""
if [ "$APT" = 1 ]; then
  export DEBIAN_FRONTEND=noninteractive NEEDRESTART_SUSPEND=1
  apt_() { apt-get -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "$@" </dev/null; }
  c_info "Updating package lists"
  apt_ update -qq || die "apt-get update failed"
  if [ "${T11N_SKIP_UPGRADE:-0}" != 1 ]; then
    c_info "Upgrading system packages (this can take a few minutes)"
    apt_ upgrade -y -qq >/dev/null || die "apt-get upgrade failed; fix it or set T11N_SKIP_UPGRADE=1"
  fi
  c_info "Installing base packages"
  installed() { dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 ~ /^i/ {print $2}' | sort -u; }
  BEFORE=$(installed)
  apt_ install -y -qq --no-install-recommends curl ca-certificates openssl tar jq >/dev/null
  NEW_PKGS=$(comm -13 <(printf '%s\n' "$BEFORE") <(installed))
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

# Remember what was added, so that uninstall.sh removes exactly that.
TRACK=$ETC/installed.json
[ -s "$TRACK" ] || echo '{}' > "$TRACK"
jq --arg new "$NEW_PKGS" '.packages = (((.packages // []) + ($new | split("\n") | map(select(. != "")))) | unique)' "$TRACK" > "$TRACK.new"
chmod 0600 "$TRACK.new"
mv -f "$TRACK.new" "$TRACK"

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
Description=T11N Panel agent (privileged)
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
Description=T11N Panel (web)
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

if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q 'Status: active'; then
  ufw allow "$PORT/tcp" >/dev/null 2>&1 && c_info "ufw: allowed panel port $PORT"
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
printf '%s\n' "${G}  │${R}  ${B}T11N Panel $TAG is ready${R}"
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
[ "$UPGRADE" = 0 ] && echo "  ${B}Next:${R} sign in and open the App Store to choose a web server, database, email…" && echo
echo "  ${D}• Change the password after the first login (top-right menu → Change password)."
echo "  • Show this again:        sudo t11n info"
echo "  • Reset the password:     sudo -u $USER_NAME $BIN passwd -config $ETC/config.json admin"
echo "  • The certificate is self-signed: your browser warns once."
echo "  • Cloud firewall / NAT?   open TCP $PORT in your provider's dashboard.${R}"
[ -f /var/run/reboot-required ] && echo && c_warn "The system upgrade needs a reboot: run 'reboot' when it suits you."
echo
}

main "$@"; exit
