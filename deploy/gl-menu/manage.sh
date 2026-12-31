#!/bin/sh
set -eu
cd "$(dirname "$0")"
case "${1:-}" in install|uninstall|check) mode=$1;; *) exit 2;; esac
root=
upgrade=0
if [ "${2:-}" = "--test" ]; then
  root=$PWD/fixture
else
  [ "$(cat /tmp/sysinfo/model)" = "GL.iNet GL-MT3600BE" ]
  [ "$(cat /etc/glversion)" = 4.9.2 ]
fi
menu=$root/usr/share/oui/menu.d/f50manager.json
view=$root/www/views/gl-sdk4-ui-f50manager.common.js
lang=$root/www/i18n/gl-sdk4-ui-f50manager
tmp=$(mktemp -d)
trap 'rm -f "$tmp"/view.gz "$tmp"/*.json "$tmp"/current; rmdir "$tmp"' EXIT
gzip -c view.js > "$tmp/view.gz"
for l in zh-cn zh-tw en de es it ja; do
  case "$l" in zh-*) title='F50 管理';; *) title='F50 Manager';; esac
  printf '{"menu_f50manager":"%s"}\n' "$title" > "$tmp/$l.json"
done
# Never take over an existing resource with different content.
same() {
  if [ -L "$2" ]; then exit 1; fi
  if [ -e "$2" ]; then cmp "$1" "$2"; else [ "$mode" != check ]; fi
}
[ ! -e "$view" ]
same f50manager.json "$menu"
if [ -f "$view.gz" ] && [ ! -L "$view.gz" ]; then
  gzip -dc "$view.gz" > "$tmp/current"
  if ! cmp -s view.js "$tmp/current"; then
    [ "$mode" = install ] || exit 1
    case "$(sha256sum "$tmp/current" | cut -d' ' -f1)" in
      20f6c98ce45e2484e79425abd8747ff9df0a8f3f5102ba0842f53b7a825f0620|ebd90f40d55a3d1c2594be36b85de8ff37d7902d819a3db45a019e30da601733) ;;
      *) exit 1;;
    esac
    upgrade=1
  fi
else
  [ "$mode" != check ] && [ ! -L "$view.gz" ] || exit 1
fi
for l in zh-cn zh-tw en de es it ja; do same "$tmp/$l.json" "$lang.$l.json"; done
add() {
  if [ ! -e "$2" ]; then cp "$1" "$2"; chmod 644 "$2"; fi
}
case "$mode" in
  install)
    if [ "${upgrade:-0}" = 1 ]; then
      cp "$tmp/view.gz" "$view.gz"
    fi
    add "$tmp/view.gz" "$view.gz"
    for l in zh-cn zh-tw en de es it ja; do add "$tmp/$l.json" "$lang.$l.json"; done
    add f50manager.json "$menu"
    ;;
  uninstall)
    rm -f "$menu" "$view.gz"
    for l in zh-cn zh-tw en de es it ja; do rm -f "$lang.$l.json"; done
    ;;
esac
echo "F50 menu: $mode OK"
