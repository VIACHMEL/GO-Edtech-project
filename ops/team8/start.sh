#!/bin/bash
set -eu
cd /work/lentium
test "$(id -u)" = 0 || { echo "sudo /work/start.sh"; exit 1; }
conf=$PWD/config/supervisor.conf
if ! supervisorctl -c "$conf" pid >/dev/null 2>&1; then
  supervisord -c "$conf"
  sleep 5
fi
supervisorctl -c "$conf" status
