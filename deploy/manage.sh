#!/bin/sh
set -eu
[ "$(id -u)" = 0 ] || { echo 'Run as root' >&2; exit 1; }
cd "$(dirname "$0")"
bin=/usr/bin/f50-manager
auth=/etc/f50-manager/manager.auth
if [ -f /etc/rc.common ] && [ -x /sbin/procd ]; then
 unit=/etc/init.d/f50-manager
 template=f50-manager.init
 mode=755
 service_ctl() { "$unit" "$1"; }
 reload_units() { :; }
elif [ -d /run/systemd/system ]; then
 unit=/etc/systemd/system/f50-manager.service
 template=f50-manager.service
 mode=644
 service_ctl() { systemctl "$1" f50-manager.service; }
 reload_units() { systemctl daemon-reload; }
else echo 'Unsupported service manager' >&2; exit 1
fi
stage() {
 [ -s "$1" ] || { echo 'Missing binary' >&2; exit 1; }
 cp "$1" "$bin.new"
 chmod 755 "$bin.new"
 "$bin.new" -h >/dev/null 2>&1
}
case "${1:-}" in
 install)
 [ ! -e "$bin" ] && [ ! -e "$unit" ] || { echo 'Already installed'; exit 1; }
 command -v gphoto2 >/dev/null
 stage ../bin/f50-manager
 mkdir -p /etc/f50-manager
 chmod 700 /etc/f50-manager
 if [ ! -f "$auth" ]; then
  printf 'Admin password (12+ bytes): '
  if command -v stty >/dev/null; then
   saved=$(stty -g)
   trap 'stty "$saved"' EXIT
   trap 'exit 1' INT TERM HUP
   stty -echo
   IFS= read -r password
   stty "$saved"
   trap - EXIT INT TERM HUP
  else
   IFS= read -rs password || { echo 'No hidden password input. Pre-create the auth file with -init.' >&2; exit 1; }
  fi
  printf '\n'
  printf '%s' "$password" | "$bin.new" -init -auth "$auth"
  unset password
 fi
 mv "$bin.new" "$bin"
 cp "$template" "$unit"
 chmod "$mode" "$unit"
 reload_units
 service_ctl enable
 service_ctl start
 ;;
 upgrade|rollback)
 [ -x "$bin" ] && [ -f "$unit" ] && [ -s "$auth" ] || exit 1
 if [ "$1" = upgrade ]; then
  stage ../bin/f50-manager
 else
  stage "$bin.previous"
 fi
 # Keep the running version as a hard link until the replacement is ready.
 ln -f "$bin" "$bin.backup"
 service_ctl stop
 mv -f "$bin.backup" "$bin.previous"
 mv -f "$bin.new" "$bin"
 service_ctl start
 ;;
 uninstall)
 [ -f "$unit" ] || exit 1
 service_ctl stop
 service_ctl disable
 rm -f "$unit" "$bin" "$bin.previous" "$bin.new" "$bin.backup"
 reload_units
 echo "Credentials retained in $auth"
 ;;
 *) echo 'Usage: sh deploy/manage.sh install|upgrade|rollback|uninstall' >&2; exit 2;;
esac
