#!/bin/bash
# Manual recovery after a fresh Ubuntu 24.04 container, with /work mounted intact.
set -euo pipefail
umask 077
cd /work/lentium
test "$(id -u)" = 0
test "$(cat db/PG_VERSION)" = 16
test ! -f db/postmaster.pid || { echo "Check database process and PID file first"; exit 1; }
test ! -f logs/supervisor.pid || { echo "Check supervisor process and PID file first"; exit 1; }
test -f config/dbpass && test -f etc/edtech-stage/app.env
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends postgresql-common
if ! grep -Eq '^create_main_cluster *= *false' /etc/postgresql-common/createcluster.conf; then
  echo "create_main_cluster = false" >> /etc/postgresql-common/createcluster.conf
fi
apt-get install -y --no-install-recommends postgresql-16 nginx python3-venv curl ca-certificates supervisor libreoffice-impress poppler-utils fonts-liberation fonts-dejavu-core
id edtechstage >/dev/null 2>&1 || useradd -r -M -d /work/lentium/home -s /usr/sbin/nologin edtechstage
chown -R postgres:postgres db socket
chown -R edtechstage:edtechstage home uploads task-data
chown -R root:edtechstage opt/go-edtech-stage/releases
nginx -t -c "$PWD/config/nginx.conf"
python3 config/launch.py check
echo 'Ready for manual start with sudo /work/start.sh'
