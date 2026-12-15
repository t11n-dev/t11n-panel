#!/usr/bin/env bash
# T11N Panel uninstaller: removes the panel and everything it installed.
#
#   curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/uninstall.sh | sudo bash
#
# The panel records each package, repository and file it adds in
# /etc/t11n/installed.json. Only those are removed: software that was on the
# server before, or that something you installed yourself needs, is kept.
#
# Never touched: the SSH server, its settings, and the SSH users you created —
# removing them could lock you out of the server.
#
# Options (environment variables, placed after sudo):
#   T11N_YES=1        do not ask for confirmation
#   T11N_KEEP_DATA=1  keep websites, apps, databases, mailboxes, Docker data and backups
set -euo pipefail

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m!!\033[0m %s\n' "$*" >&2; }

main() {
[ "$(id -u)" -eq 0 ] || { echo "run as root (pipe into: sudo bash)" >&2; exit 1; }
KEEP=${T11N_KEEP_DATA:-0}
TRACK=/etc/t11n/installed.json
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_SUSPEND=1

# ---------------------------------------------------------------- confirm
if [ "${T11N_YES:-0}" != 1 ]; then
  { : </dev/tty; } 2>/dev/null || { echo "No terminal to confirm on. Run again with T11N_YES=1." >&2; exit 1; }
  {
    echo
    echo "This removes T11N Panel and everything it installed."
    if [ "$KEEP" = 1 ]; then
      echo "Data is KEPT: /srv, /var/backups/t11n, databases, mailboxes and Docker data."
    else
      printf '\033[1;31m%s\033[0m\n' "All websites, apps, databases, mailboxes, containers and local backups are DELETED."
      echo "(To keep them, stop here and run again with T11N_KEEP_DATA=1.)"
    fi
    printf 'Type "yes" to continue: '
  } >/dev/tty
  read -r REPLY </dev/tty || REPLY=""
  [ "$REPLY" = yes ] || { echo "Cancelled: nothing was changed." >&2; exit 1; }
fi

# ---------------------------------------------------------------- what we added
PKGS=() REPOS=()
if [ -s "$TRACK" ] && command -v jq >/dev/null; then
  mapfile -t PKGS < <(jq -r '.packages // [] | .[]' "$TRACK")
  mapfile -t REPOS < <(jq -r '.repos // [] | .[]' "$TRACK")
else
  warn "No install record found (panel older than v0.3): system packages are left alone."
fi
PORT=$(sed -n 's/.*"listen"[^:]*: *"[^"]*:\([0-9]*\)".*/\1/p' /etc/t11n/config.json 2>/dev/null | head -1 || true)
added() { local p; for p in "${PKGS[@]}"; do [ "$p" = "$1" ] && return 0; done; return 1; }
installed() { dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' 2>/dev/null | awk '$1 ~ /^i/ {print $2}' | sort -u; }

# ---------------------------------------------------------------- stop & remove
say "Stopping the panel"
systemctl disable --now t11n-panel t11n-agent >/dev/null 2>&1 || true

say "Removing apps"
for u in /etc/systemd/system/t11n-app-*.service; do
  [ -e "$u" ] || continue
  systemctl disable --now "$(basename "$u")" >/dev/null 2>&1 || true
  rm -f "$u"
done
if command -v docker >/dev/null; then
  for f in /srv/compose/*/compose.yaml; do
    [ -e "$f" ] || continue
    if [ "$KEEP" = 1 ]; then docker compose -f "$f" down >/dev/null 2>&1 || true
    else docker compose -f "$f" down -v >/dev/null 2>&1 || true; fi
  done
fi

say "Removing website configuration"
rm -f /etc/nginx/conf.d/t11n-*.conf /etc/apache2/sites-enabled/t11n-*.conf /etc/apache2/sites-available/t11n-*.conf \
  /etc/apache2/conf-enabled/t11n.conf /etc/apache2/conf-available/t11n.conf /etc/fail2ban/jail.d/t11n.local /etc/cron.d/t11n
for pool in /etc/php/*/fpm/pool.d/t11n-*.conf; do
  [ -e "$pool" ] || continue
  v=$(echo "$pool" | cut -d/ -f4)
  rm -f "$pool"
  systemctl restart "php$v-fpm" >/dev/null 2>&1 || true
done
if [ -n "$PORT" ] && command -v ufw >/dev/null; then ufw delete allow "$PORT/tcp" >/dev/null 2>&1 || true; fi

# ---------------------------------------------------------------- packages
if [ "${#PKGS[@]}" -gt 0 ] && command -v apt-get >/dev/null; then
  HAVE=$(installed)
  CAND=()
  for p in "${PKGS[@]}"; do
    case "$p" in openssh-*|sudo) continue ;; esac
    grep -qxF -- "$p" <<<"$HAVE" && CAND+=("$p")
  done
  if [ "${#CAND[@]}" -gt 0 ]; then
    say "Removing the software installed by the panel"
    for s in nginx apache2 mariadb postgresql redis-server docker docker.socket containerd postfix dovecot opendkim pure-ftpd fail2ban; do
      for p in "${CAND[@]}"; do case "$p" in "${s%.*}"|"${s%.*}"-*|docker-ce|containerd.io) systemctl stop "$s" >/dev/null 2>&1 || true; break ;; esac; done
    done
    if added ufw; then ufw --force disable >/dev/null 2>&1 || true; fi
    # Software we did not install may depend on packages we did: follow the
    # dependencies of everything else on the system and keep what it reaches.
    mapfile -t GONE < <(dpkg-query -W -f '${db:Status-Abbrev}\t${Package}\t${Pre-Depends}, ${Depends}\t${Provides}\n' | awk -F'\t' '
      NR == FNR { mine[$1] = 1; next }
      $1 !~ /^i/ { next }
      {
        have[$2] = 1; deps[$2] = $3
        n = split($4, v, /, */)
        for (i = 1; i <= n; i++) { sub(/[ (:].*/, "", v[i]); if (v[i] != "" && !(v[i] in prov)) prov[v[i]] = $2 }
        if (!($2 in mine)) { keep[$2] = 1; todo[++top] = $2 }
      }
      END {
        while (top > 0) {
          n = split(deps[todo[top--]], d, /, */)
          for (i = 1; i <= n; i++) {
            m = split(d[i], alt, / *\| */)
            for (j = 1; j <= m; j++) {
              q = alt[j]; gsub(/^ +/, "", q); sub(/[ (:].*/, "", q)
              if (!(q in have)) q = prov[q]
              if (q == "") continue
              if (!(q in keep)) { keep[q] = 1; todo[++top] = q }
              break
            }
          }
        }
        for (q in mine) if ((q in have) && !(q in keep)) print q
      }' <(printf '%s\n' "${CAND[@]}") - | sort)
    # Double-check with apt before touching anything.
    if [ "${#GONE[@]}" -gt 0 ]; then
      EXTRA=$(comm -23 <(apt-get -s remove "${GONE[@]}" 2>/dev/null | awk '$1 == "Remv" {print $2}' | sort -u) <(printf '%s\n' "${GONE[@]}" | sort -u) | tr '\n' ' ')
      if [ -n "$EXTRA" ]; then
        warn "Packages were left installed: removing them would also remove $EXTRA"
        GONE=()
      fi
    fi
    VERB=purge
    [ "$KEEP" = 1 ] && VERB=remove
    if [ "${#GONE[@]}" -gt 0 ]; then
      apt-get -o DPkg::Lock::Timeout=600 "$VERB" -y -qq "${GONE[@]}" >/dev/null </dev/null || warn "apt could not remove everything; see: apt-get $VERB ${GONE[*]}"
    fi
    LEFT=$(comm -12 <(printf '%s\n' "${CAND[@]}" | sort -u) <(installed) | tr '\n' ' ')
    [ -z "$LEFT" ] || say "Kept because other software needs them: $LEFT"
  fi
fi
for r in "${REPOS[@]}"; do
  case "$r" in *..*) ;; /etc/apt/*) rm -f -- "$r" ;; esac
done

# ---------------------------------------------------------------- data of removed software
gone() { added "$1" && ! installed | grep -qxF -- "$1"; }
if [ "$KEEP" != 1 ]; then
  say "Deleting data"
  if gone mariadb-server; then rm -rf /var/lib/mysql; installed | grep -qE '^(mariadb|mysql)-common$' || rm -rf /etc/mysql; fi
  if gone postgresql; then rm -rf /var/lib/postgresql /etc/postgresql /var/log/postgresql; fi
  if gone redis-server; then rm -rf /var/lib/redis /etc/redis; fi
  if gone docker-ce; then rm -rf /var/lib/docker /var/lib/containerd /etc/docker; fi
  if gone dovecot-core; then rm -rf /etc/dovecot /var/lib/dovecot; fi
  if gone postfix; then rm -rf /etc/postfix /var/lib/postfix /var/spool/postfix; fi
  if gone opendkim; then rm -rf /etc/opendkim /etc/opendkim.conf; fi
  rm -rf /var/mail/vhosts /srv/apps /srv/sites /srv/www /srv/compose /var/backups/t11n
fi
if gone nginx; then rm -rf /etc/nginx /var/log/nginx; fi
if gone apache2; then rm -rf /etc/apache2 /var/log/apache2 /var/lib/apache2; fi
if gone pure-ftpd; then rm -rf /etc/pure-ftpd /etc/ssl/private/pure-ftpd.pem; fi
if gone fail2ban; then rm -rf /etc/fail2ban /var/lib/fail2ban; fi
if ! installed | grep -qx ufw; then rm -rf /etc/ufw; fi
if ! installed | grep -q '^php' && [ "${#REPOS[@]}" -gt 0 ]; then rm -rf /etc/php; fi

# ---------------------------------------------------------------- users & panel
drop_user() { if id "$1" >/dev/null 2>&1; then userdel "$1" 2>/dev/null || true; fi; }
if gone polkitd; then drop_user polkitd; fi
if [ "$KEEP" != 1 ]; then
  if gone mariadb-server; then drop_user mysql; drop_user _galera; fi
  if gone postgresql; then drop_user postgres; fi
  if gone opendkim; then drop_user opendkim; fi
  if gone postfix; then rm -f /etc/aliases /etc/aliases.db /etc/mailname; fi
  for u in $(getent passwd | cut -d: -f1 | grep -E '^(app|site)-' || true) vmail; do
    id "$u" >/dev/null 2>&1 || continue
    pkill -KILL -u "$u" 2>/dev/null || true
    userdel "$u" 2>/dev/null || true
  done
fi
userdel t11n-pma 2>/dev/null || true

say "Removing the panel"
rm -f /etc/systemd/system/t11n-panel.service /etc/systemd/system/t11n-agent.service /usr/local/bin/t11n /usr/local/bin/t11n.new
rm -rf /etc/t11n /var/lib/t11n /var/lib/t11n-acme /var/lib/t11n-tools /var/log/t11n /run/t11n /opt/t11n
userdel t11n 2>/dev/null || true
systemctl daemon-reload
systemctl reset-failed 't11n-*' 2>/dev/null || true
for s in nginx apache2; do systemctl is-active -q "$s" 2>/dev/null && systemctl reload "$s" 2>/dev/null || true; done

echo
say "T11N Panel has been removed."
[ "$KEEP" != 1 ] || echo "   Your data was kept in /srv, /var/backups/t11n, /var/lib and /var/mail/vhosts."
[ ! -f /etc/ssh/sshd_config.d/00-t11n.conf ] || echo "   Your SSH settings were kept (/etc/ssh/sshd_config.d/00-t11n.conf) so you are not locked out."
for p in "${PKGS[@]}"; do
  [ "$p" != openssh-server ] || echo "   The SSH server was kept too. To remove it: apt-get purge openssh-server"
done
echo
}

main "$@"; exit
