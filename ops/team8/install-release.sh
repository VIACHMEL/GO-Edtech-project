#!/bin/bash
# Called over SSH only after a SHA has been approved.
set -euo pipefail
umask 077
cd /work/lentium
exec 9>logs/deploy.lock
flock -n 9
old=$1 sha=$2 archive=$3 digest=$4
[[ $old =~ ^[0-9a-f]{40}$ && $sha =~ ^[0-9a-f]{40}$ && $old == "$(cat config/release)" ]]
[[ $archive =~ ^/work/lentium/backup/release\.[a-zA-Z0-9]{8}$ && $digest =~ ^[0-9a-f]{64}$ ]]
printf '%s  %s\n' "$digest" "$archive" | sha256sum -c -
root=$PWD/opt/go-edtech-stage/releases
next=$root/$sha
prev=$root/$old
mkdir -m 750 "$next"
chown edtechstage:edtechstage "$next"
runuser -u edtechstage -- tar --no-same-owner -xzf - -C "$next" < "$archive"
diff -qr "$prev/backend/internal/db/migrations" "$next/backend/internal/db/migrations"
cmp "$prev/frontend/requirements.txt" "$next/frontend/requirements.txt"
cp -a "$prev/frontend/.venv" "$next/frontend/"
cp -a "$prev/frontend/config/"{edtech_vps_settings,team8_settings}.py "$next/frontend/config/"
chown -R root:edtechstage "$next"
chmod -R u=rwX,g=rX,o= "$next"
chmod 750 "$next/bin/"{edtech-server,kompege}
install -d -m 750 -o edtechstage -g edtechstage "$next/frontend/staticfiles"
(
    cd "$next/frontend"
    for cmd in check 'collectstatic --noinput'; do
        runuser -u edtechstage -- env DJANGO_SECRET_KEY="$(openssl rand -hex 32)" DJANGO_SETTINGS_MODULE=config.team8_settings .venv/bin/python manage.py $cmd
    done
)
runuser -u postgres -- pg_dump -h "$PWD/socket" -Fc edtech_stage_db > "$archive.dump"
pg_restore -l "$archive.dump" >/dev/null
cp -a "$next/frontend/staticfiles" "$archive.static"
chmod -R a+rX "$archive.static"
ctl=(supervisorctl -c "$PWD/config/supervisor.conf")
activate() {
    printf '%s\n' "$1" > config/release.next
    mv -T config/release.next config/release
    "${ctl[@]}" restart go django
    sleep 4
    ./verify.sh
}
rollback() {
    trap - ERR
    if [[ -d "$archive.previous" ]]; then
        if [[ -e staticfiles ]]; then mv -T staticfiles "$archive.failed"; fi
        mv -T "$archive.previous" staticfiles
        activate "$old"
    fi
    exit 1
}
trap rollback ERR
mv -T staticfiles "$archive.previous"
mv -T "$archive.static" staticfiles
activate "$sha"
trap - ERR
echo "Active release $sha. Previous static files and database backup: $archive.previous $archive.dump"
