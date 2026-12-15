#!/usr/bin/env bash
# t11n panel uninstaller.
#
#   curl -fsSL https://raw.githubusercontent.com/t11n-dev/t11n-panel/main/deploy/uninstall.sh | sudo bash
#
# By default only the panel is removed (binary, services, config, panel
# database). Your apps, websites, databases, Docker and backups keep running,
# so the runtimes (/opt/t11n), app env files and certificates are kept.
#
#   T11N_PURGE=1   also remove everything the panel created: app services and
#                  users, nginx sites and certificates, PHP pools, cron jobs,
#                  /srv/apps, /srv/www, /srv/compose and /var/backups/t11n.
#                  Packages (nginx, MariaDB, PostgreSQL, Docker…) and their
#                  databases are never removed.
set -euo pipefail

[ "$(id -u)" -eq 0 ] || { echo "run as root (pipe into: sudo bash)" >&2; exit 1; }
say() { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
PURGE=${T11N_PURGE:-0}

say "Stopping t11n services"
systemctl disable --now t11n-panel t11n-agent 2>/dev/null || true
rm -f /etc/systemd/system/t11n-panel.service /etc/systemd/system/t11n-agent.service

if [ "$PURGE" = 1 ]; then
  say "Removing apps"
  for u in /etc/systemd/system/t11n-app-*.service; do
    [ -e "$u" ] || continue
    systemctl disable --now "$(basename "$u")" 2>/dev/null || true
    rm -f "$u"
  done
  say "Removing websites, PHP pools and certificates"
  rm -f /etc/nginx/conf.d/t11n-*.conf
  find /etc/php -path '*/fpm/pool.d/t11n-*.conf' -delete 2>/dev/null || true
  for s in /etc/php/*/fpm; do
    [ -d "$s" ] && systemctl restart "php$(basename "$(dirname "$s")")-fpm" 2>/dev/null || true
  done
  command -v nginx >/dev/null && nginx -t >/dev/null 2>&1 && systemctl reload nginx 2>/dev/null || true
  say "Removing cron jobs and files"
  rm -f /etc/cron.d/t11n
  rm -rf /srv/apps /srv/www /srv/compose /var/backups/t11n /var/log/t11n /var/lib/t11n-acme
  say "Removing app and site users"
  for u in $(getent passwd | cut -d: -f1 | grep -E '^(app|site)-' || true); do
    userdel "$u" 2>/dev/null || true
  done
fi

say "Removing the panel"
rm -f /usr/local/bin/t11n /usr/local/bin/t11n.new
rm -rf /var/lib/t11n /run/t11n
if [ "$PURGE" = 1 ]; then
  rm -rf /etc/t11n /opt/t11n
else
  # Running apps read /etc/t11n/apps/*.env and runtimes in /opt/t11n; nginx uses /etc/t11n/certs.
  rm -rf /etc/t11n/config.json /etc/t11n/tls /etc/t11n/acme /etc/t11n/s3.json
fi
userdel t11n 2>/dev/null || true
systemctl daemon-reload

echo
say "t11n panel has been removed."
[ "$PURGE" = 1 ] || echo "   Apps, websites and backups were kept. Run with T11N_PURGE=1 to remove them too."
echo "   Installed packages (nginx, ufw, databases, Docker…) were not touched."
