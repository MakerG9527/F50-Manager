#!/bin/sh
# Run from a private directory on tmpfs. No MTP requests, no flash writes.
set -eu
umask 077
cd "$(dirname "$0")"
[ ! -e samples.csv ] || exit 1
interface=${1:-eth2}
echo $$ > monitor.pid
echo 'unix,pid,rss_kib,peak_kib,available_kib,tmp_free_kib,link' > samples.csv
i=0
while [ "$i" -le 288 ]; do
 pid=$(pidof f50-manager 2>/dev/null || true)
 rss=0
 peak=0
 case "$pid" in
  ''|*[!0-9]*) pid=0 ;;
  *)
   rss=$(awk '/^VmRSS:/{print $2}' /proc/"$pid"/status 2>/dev/null || true)
   peak=$(awk '/^VmHWM:/{print $2}' /proc/"$pid"/status 2>/dev/null || true)
   ;;
 esac
 available=$(awk '/^MemAvailable:/{print $2}' /proc/meminfo)
 free=$(df -k /tmp | awk 'END{print $4}')
 link=$(cat "/sys/class/net/$interface/operstate" 2>/dev/null || echo missing)
 echo "$(date +%s),$pid,${rss:-0},${peak:-0},$available,$free,$link" >> samples.csv
 i=$((i+1))
 if [ "$i" -le 288 ]; then sleep 300; fi
done
echo complete > done
