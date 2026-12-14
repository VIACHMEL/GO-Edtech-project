#!/usr/bin/env bash
# Run on the staging VPS from the approved release. No write without --write.
set -euo pipefail

fail() { printf 'STOP: %s\n' "$*" >&2; exit 1; }
(($# >= 1)) || fail 'Использование: bash vps-import.sh FULL_SHA [--refs=FILE] [--include-archive] [--write]'
sha=$1
[[ "$sha" =~ ^[0-9a-f]{40}$ ]] || fail 'Нужен полный SHA релиза'
shift
write=false
archive=false
refs=
for opt in "$@"; do
    case "$opt" in
        --write) write=true ;;
        --include-archive) archive=true ;;
        --refs=/*)
            [[ -z "$refs" ]] || fail 'Укажите один файл ID'
            refs="${opt#--refs=}" ;;
        *) fail 'Ожидается --refs=/путь/к/файлу, --include-archive или --write' ;;
    esac
done
((EUID == 0)) || fail 'Команда предназначена для оператора VPS'
app=/opt/go-edtech-stage
release="$app/releases/$sha"
data=/var/lib/edtech-stage/task-data
envfile=/etc/edtech-stage/app.env
unit=edtech-kompege
service=edtech-stage-go.service
check_release() {
    [[ "$(readlink -f "$app/bin/edtech-server")" == "$release/bin/edtech-server" ]] || fail 'SHA не совпадает с текущим релизом'
    systemctl is-active --quiet "$service" || fail 'Сервис Go не запущен'
    local pid
    pid="$(systemctl show -p MainPID --value "$service")"
    [[ "$(readlink -f "/proc/$pid/exe")" == "$release/bin/edtech-server" ]] || fail 'Процесс работает с другой сборкой'
    [[ -x "$release/bin/kompege" ]] || fail 'Нет импортёра в релизе'
    if systemctl is-active --quiet "$unit.service"; then fail 'Импорт уже идёт'; fi
}
check_release
cmd=("$release/bin/kompege" --catalog)
# Retain the original all-catalog invocation when no snapshot is supplied.
if [[ -z "$refs" || "$archive" == true ]]; then cmd+=(--include-archive); fi
if [[ -n "$refs" ]]; then
    [[ -f "$refs" && -s "$refs" ]] || fail 'Файл ID отсутствует или пуст'
    runuser -u edtechstage -- test -r "$refs" || fail 'Нет доступа к списку ID'
    cmd+=("--refs=$refs")
fi
df -h "$data" /var/backups/edtech-stage
if [[ "$write" == false ]]; then
    exec runuser -u edtechstage -- "${cmd[@]}"
fi

umask 077
runuser -u edtechstage -- test -w "$data"
# Ensure the import service targets the database being backed up.
env_opts=(--uid=edtechstage -p "EnvironmentFile=$envfile" "--setenv=DATA_ROOT=$data")
systemd-run --quiet --wait --pipe --collect "${env_opts[@]}" /usr/bin/python3 - <<'PY'
import os
from urllib.parse import parse_qs, unquote, urlsplit
u = urlsplit(os.environ["DATABASE_URL"])
if (u.scheme not in ("postgres", "postgresql") or u.hostname not in ("localhost", "127.0.0.1", "::1")
        or unquote(u.path) != "/edtech_stage_db" or (u.port or 5432) != 5432
        or any(k.lower() in {"host", "hostaddr", "port", "dbname", "service"} for k in parse_qs(u.query, keep_blank_values=True))):
    raise SystemExit("STOP: проверьте целевую БД")
PY
backup="$(mktemp -d /var/backups/edtech-stage/kege-XXXXXXXX)"
echo "Резервная копия $backup"
runuser -u postgres -- pg_dump -p 5432 -Fc -d edtech_stage_db > "$backup/db.dump"
pg_restore -l "$backup/db.dump" >/dev/null
tar -C "$data" -cf "$backup/files.tar" .
tar -tf "$backup/files.tar" >/dev/null
check_release
systemd-run --unit="$unit" --collect "${env_opts[@]}" "${cmd[@]}" --write
echo 'Журнал запуска доступен через journalctl -fu edtech-kompege'
