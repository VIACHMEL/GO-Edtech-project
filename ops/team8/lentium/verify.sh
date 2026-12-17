#!/bin/bash
set -euo pipefail
cd /work/lentium
supervisorctl -c "$PWD/config/supervisor.conf" status
for uri in /health /login/ /; do
 curl -fsS -H 'Host: lentium.promodetector.top' -o /dev/null -w "$uri %{http_code}\n" "http://127.0.0.1:18082$uri"
done
runuser -u postgres -- psql -h "$PWD/socket" -XAt -d edtech_stage_db -c 'select count(*) as tasks from tasks'
