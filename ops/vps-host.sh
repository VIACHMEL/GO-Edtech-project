#!/usr/bin/env bash
# Host-side part of move-vps.sh. Never source the application's environment as root.
set -Eeuo pipefail
umask 077
export LC_ALL=C SYSTEMD_PAGER=cat
app=/opt/go-edtech-stage
data=/var/lib/edtech-stage
config=/etc/edtech-stage
backups=/var/backups/edtech-stage
marker=$backups/move-frozen
domain=edtech.promodetector.top
units=(edtech-stage-go.service edtech-stage-django.service)
db=edtech_stage_db
role=edtech_stage_app
fail() { echo "STOP: $*" >&2; exit 1; }
pg() { runuser -u postgres -- "$@"; }
sql() { pg psql -XAtq -v ON_ERROR_STOP=1 -p 5432 -d "$1" -c "$2"; }
absent() { [[ ! -e $1 && ! -L $1 ]] || fail "Уже существует $1"; }
idle() {
    if systemctl is-active --quiet edtech-kompege.service; then fail 'Идёт импорт банка'; fi
    [[ $(sql "$db" "SELECT count(*) FROM task_import_runs WHERE status='running'") == 0 ]] || fail 'Есть незавершённый импорт'
}
platform() {
    [[ $EUID == 0 && $(uname -m) == x86_64 ]] || fail 'Нужны root и x86_64'
    . /etc/os-release
    [[ $ID == ubuntu && $VERSION_ID == 24.04 ]] || fail 'Проверено для Ubuntu 24.04'
    [[ $(sql postgres 'SHOW server_version_num') == 16* ]] || fail 'Нужен PostgreSQL 16 на порту 5432'
    for tool in pg_dump pg_restore python3 flock sha256sum curl caddy soffice pdftoppm openssl ss; do
        command -v "$tool" >/dev/null || fail "Нет $tool"
    done
    python3 -c 'import venv,ensurepip,sys; assert sys.version_info[:2]==(3,12)'
}
space() {
    local free
    free=$(df --output=avail -B1 "$1" | tail -1)
    ((free >= $2)) || fail "Недостаточно места в $1, нужно $2 байт"
}
audit() {
    platform
    absent "$marker"
    idle
    local service pid
    for service in "${units[@]}"; do
        systemctl is-active --quiet "$service"
        systemctl is-enabled --quiet "$service"
        [[ $(systemctl show -p User --value "$service") == edtechstage ]]
        [[ $(systemctl show -p EnvironmentFiles --value "$service") == "$config/app.env (ignore_errors=no)" ]]
    done
    [[ $(readlink -f "$app/frontend") == "$release/frontend" ]]
    [[ $(readlink -f "$app/bin/edtech-server") == "$release/bin/edtech-server" ]]
    pid=$(systemctl show -p MainPID --value "${units[0]}")
    [[ $(readlink -f "/proc/$pid/exe") == "$release/bin/edtech-server" ]]
    [[ $(systemctl show -p DropInPaths --value "${units[0]}") == "/etc/systemd/system/edtech-stage-go.service.d/20-task-data.conf" ]]
    [[ -z $(systemctl show -p DropInPaths --value "${units[1]}") ]]
    python3 - "$pid" <<'PY'
import sys
from urllib.parse import urlsplit, parse_qs
env = dict(s.split('=',1) for s in open('/proc/'+sys.argv[1]+'/environ','rb').read().decode().split('\0') if '=' in s)
u = urlsplit(env["DATABASE_URL"])
assert u.hostname in ('localhost','127.0.0.1','::1') and (u.port or 5432)==5432
assert u.username=='edtech_stage_app' and u.path=='/edtech_stage_db'
assert set(parse_qs(u.query,keep_blank_values=True)) <= {'sslmode'}
assert env['UPLOAD_DIR']=='/var/lib/edtech-stage/uploads'
assert env['DATA_ROOT']=='/var/lib/edtech-stage/task-data'
assert env['BOARD_ORIGIN']=='https://edtech.promodetector.top'
PY
    for dir in "$data/uploads" "$data/task-data"; do
        [[ $(realpath "$dir") == "$dir" && -d $dir ]]
        [[ -z $(find "$dir" ! -type d ! -type f -print -quit) ]] || fail "Специальные файлы в $dir"
    done
    [[ -s $config/app.env && -s $release/frontend/config/edtech_vps_settings.py ]]
    [[ $(grep -c '^DATABASE_URL=' "$config/app.env") == 1 ]]
    [[ $(stat -c '%u:%a' "$backups") == 0:700 ]]
    [[ -x $release/bin/kompege && -x /opt/edtech-toolchain/node/bin/node && -x /opt/edtech-toolchain/go/bin/go ]]
    sql "$db" "SELECT source_site,count(*) FROM tasks GROUP BY 1 ORDER BY 1; SELECT pg_database_size(current_database())"
    du -sh "$data/task-data" "$data/uploads" "$release" /opt/edtech-toolchain
    df -h "$backups"
    echo "SOURCE OK $sha"
}
target() {
    platform
    for path in "$app" "$data" "$config" /opt/edtech-toolchain "$marker" /etc/caddy/edtech-stage.caddy; do absent "$path"; done
    for unit in "${units[@]}"; do
        [[ $(systemctl show -p LoadState --value "$unit") == not-found ]]
        absent "/etc/systemd/system/$unit"
        absent "/etc/systemd/system/$unit.d"
    done
    if getent passwd edtechstage >/dev/null || getent group edtechstage >/dev/null; then fail 'Уже есть edtechstage'; fi
    [[ $(sql postgres "SELECT count(*) FROM pg_database WHERE datname='$db'") == 0 ]] || fail 'БД уже существует'
    [[ $(sql postgres "SELECT count(*) FROM pg_roles WHERE rolname='$role'") == 0 ]] || fail 'Роль уже существует'
    [[ -z $(ss -H -ltn '( sport = :18080 or sport = :18081 )') ]] || fail 'Порты заняты'
    [[ -f /etc/caddy/Caddyfile && ! -L /etc/caddy/Caddyfile ]]
    if grep -Fq "$domain" /etc/caddy/Caddyfile; then fail 'Домен уже настроен'; fi
    systemctl is-active --quiet caddy
    # Recheck available space after copying the backup as well.
    space /var/backups $((8*1024**3))
    space /var/lib $((8*1024**3))
    space /opt $((2*1024**3))
    df -h /opt /var/lib /var/backups
    echo 'TARGET OK'
}
prepare() {
    target
    absent "$cache"
    install -d -m 755 "$cache"
    printf '%s' "$digest" | base64 -d > "$cache/requirements.txt"
    chmod 644 "$cache/requirements.txt"
    install -d -o nobody -m 700 "$cache/probe"
    runuser -u nobody -- bash -ec '
        cd "$1/probe"
        python3 -m venv check
        check/bin/pip --no-cache-dir download --only-binary=:all: -d wheels -r ../requirements.txt gunicorn==27.0.1
        check/bin/pip install --no-index --find-links=wheels -r ../requirements.txt gunicorn==27.0.1
        check/bin/pip check
    ' bash "$cache"
    mv -T "$cache/probe/wheels" "$cache/wheels"
    chown -R root:root "$cache/wheels"
    chmod -R a+rX "$cache/wheels"
    (cd "$cache"; sha256sum requirements.txt wheels/*.whl > manifest)
    printf '%s\n' "$sha" > "$cache/sha"
    echo 'PREPARED'
}
prepared() {
    target
    [[ $(cat "$cache/sha") == "$sha" ]] || fail 'Сначала prepare для нужного SHA'
    (cd "$cache"; sha256sum -c manifest)
}
# Compare every application table and sequence, including ownership and grants.
inventory() {
    pg psql -XAtq -p 5432 -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
BEGIN READ ONLY;
SELECT format('SELECT %L, count(*) FROM public.%I',tablename,tablename)
FROM pg_tables WHERE schemaname='public' ORDER BY tablename COLLATE "C"
\gexec
SELECT format('SELECT %L,last_value,is_called FROM public.%I',sequencename,sequencename)
FROM pg_sequences WHERE schemaname='public' ORDER BY sequencename COLLATE "C"
\gexec
SELECT relname,pg_get_userbyid(relowner),coalesce(relacl::text,'')
FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind IN ('r','S')
ORDER BY relname COLLATE "C";
SELECT source_site, task_number, count(*) FROM tasks GROUP BY 1,2 ORDER BY 1,2;
ROLLBACK;
SQL
}
files() {
    (cd "$data"; find uploads task-data -type f -print0 | sort -z | xargs -0 -r sha256sum)
}

freeze() {
    audit
    absent "$run"
    local bytes
    bytes=$(du -sbL "$data/uploads" "$data/task-data" | awk '{n+=$1} END{print n}')
    space "$backups" $((bytes + 2*$(sql "$db" 'SELECT pg_database_size(current_database())') + 2*1024**3))
    mkdir -m 700 "$run" "$payload"
    # Immutable build, local Django settings and systemd units before downtime.
    tar -C / --exclude=.venv --exclude=node_modules --exclude=__pycache__ \
        -cf "$payload/release.tar" "${release#/}" opt/edtech-toolchain \
        etc/systemd/system/edtech-stage-{go,django}.service \
        etc/systemd/system/edtech-stage-go.service.d/20-task-data.conf
    cp "$config/app.env" "$payload/app.env"
    chmod 600 "$payload/app.env"
    idle
    printf '%s %s\n' "$id" "$sha" > "$marker"
    trap 'echo "STOP: проверьте службы источника. До activate доступен abort." >&2' ERR
    systemctl disable --now "${units[@]}"
    stopped
    [[ $(sql "$db" "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid()") == 0 ]] || fail 'Есть другие подключения к БД'
    pg pg_dump -p 5432 -Fc --create -d "$db" > "$payload/db.dump"
    pg_restore -f /dev/null "$payload/db.dump"
    inventory > "$payload/inventory"
    files > "$payload/files.sha256"
    tar -C "$data" -cf "$payload/storage.tar" uploads task-data
    stopped
    printf '%s %s\n' "$id" "$sha" > "$payload/identity"
    (cd "$payload"; sha256sum identity db.dump inventory files.sha256 storage.tar release.tar app.env > SHA256SUMS)
    touch "$run/complete"
    trap - ERR
    echo "FROZEN: $run. Службы остановлены до переключения или abort."
}
stopped() {
    [[ $(cat "$marker") == "$id $sha" ]] || fail 'Неверный снимок'
    for unit in "${units[@]}"; do
        [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
        [[ $(systemctl is-enabled "$unit" || :) == disabled ]]
    done
    idle
}
validate() {
    [[ $digest =~ ^[0-9a-f]{64}$ ]]
    [[ -d $payload && ! -L $payload && $(stat -c '%u:%a' "$run") == 0:700 ]]
    (cd "$payload"
     [[ $(sha256sum SHA256SUMS | cut -d' ' -f1) == "$digest" ]] || fail 'Подменён или повреждён манифест'
     sha256sum --strict -c SHA256SUMS
     [[ $(cat identity) == "$id $sha" ]]
     pg_restore -f /dev/null db.dump)
}
restore_db() {
    # Generate a new password on the destination. Never pass it in process arguments.
    local password
    password=$(openssl rand -hex 32)
    printf "CREATE ROLE %s LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '%s';\n" "$role" "$password" |
        pg psql -Xq -p 5432 -v ON_ERROR_STOP=1 -d postgres
    awk -v user="$role" -v db="$db" '
        NR==FNR {password=$0;next}
        /^DATABASE_URL=/ {n++;print "DATABASE_URL=postgres://" user ":" password "@127.0.0.1:5432/" db "?sslmode=disable";next}
        {print}
        END {if(n!=1)exit 1}
    ' - "$payload/app.env" <<< "$password" > "$config/app.env"
    chmod 600 "$config/app.env"
    unset password
    # -C restores the original database owner and database ACL. No --clean.
    pg pg_restore -p 5432 --exit-on-error --create -d postgres < "$payload/db.dump"
    inventory > "$run/restored.inventory"
    diff -u "$payload/inventory" "$run/restored.inventory"
}
restore() {
    prepared
    validate
    space /var/lib $(( $(stat -c %s "$payload/storage.tar") + 2*1024**3 ))
    install -d -m 700 "$config"
    restore_db
    useradd --system --user-group --home-dir "$data" --create-home --shell /usr/sbin/nologin edtechstage
    tar --no-same-owner -C / -xf "$payload/release.tar"
    cmp "$cache/requirements.txt" "$release/frontend/requirements.txt"
    tar --no-same-owner -C "$data" -xf "$payload/storage.tar"
    files > "$run/restored.sha256"
    cmp "$payload/files.sha256" "$run/restored.sha256"
    chmod 750 "$data" "$data/task-data"
    chmod 700 "$data/uploads"
    chown -R edtechstage:edtechstage "$data" "$release"
    install -d -m 755 "$app/bin"
    chmod 755 "$app" "$app/releases" "$release" "$release/frontend" /opt/edtech-toolchain
    ln -sT "$release/bin/edtech-server" "$app/bin/edtech-server"
    ln -sT "$release/frontend" "$app/frontend"
    umask 022
    runuser -u edtechstage -- bash -ec '
        cd "$1/frontend"
        python3 -m venv .venv
        .venv/bin/python -m pip install --no-index --find-links="$2/wheels" -r requirements.txt gunicorn==27.0.1
        .venv/bin/python -m pip check
    ' bash "$release" "$cache"
    systemctl daemon-reload
    systemd-run --quiet --wait --pipe --collect --uid=edtechstage \
        --working-directory="$release/frontend" -p "EnvironmentFile=$config/app.env" \
        "$release/frontend/.venv/bin/python" manage.py check
    systemd-run --quiet --wait --pipe --collect --uid=edtechstage \
        -p "EnvironmentFile=$config/app.env" /usr/bin/python3 -c '
import os,subprocess
from urllib.parse import urlsplit
u=urlsplit(os.environ["DATABASE_URL"])
os.environ["PGPASSWORD"]=u.password
subprocess.run(["psql","-X","-h","127.0.0.1","-p","5432","-U",u.username,"-d",u.path[1:],"-c","SELECT count(*) FROM tasks"],check=True)'
    runuser -u caddy -- test -r "$js"
    runuser -u edtechstage -- test -x "$app/bin/edtech-server"
    test -x /opt/edtech-toolchain/go/bin/go
    test -x /opt/edtech-toolchain/node/bin/node
    printf '%s %s\n' "$id" "$sha" > "$run/ready"
    echo 'RESTORED: данные сверены. Службы пока не запущены.'
}
ready() {
    [[ $(cat "$run/ready") == "$id $sha" && $(readlink -f "$app/frontend") == "$release/frontend" ]]
    [[ $(readlink -f "$app/bin/edtech-server") == "$release/bin/edtech-server" ]]
}
smoke() {
    local url="$1"
    curl -fsS --max-time 10 --retry 5 --retry-all-errors --retry-delay 2 "$url/health" |
        grep -Eq '"status"[[:space:]]*:[[:space:]]*"ok"'
    [[ $(curl -sS --retry 5 --retry-connrefused --retry-delay 2 -H "Host: $domain" -H 'X-Forwarded-Proto: https' --max-time 15 -o /dev/null -w '%{http_code}' "$url/login/") == 200 ]]
}
publish() {
    ready
    smoke http://127.0.0.1:18080
    local site=/etc/caddy/edtech-stage.caddy main=/etc/caddy/Caddyfile
    absent "$site"
    cp -a "$main" "$run/Caddyfile.before"
    cat > "$site" <<'CADDY'
edtech.promodetector.top {
    encode gzip zstd
    handle_path /static/* {
        root * /opt/go-edtech-stage/frontend/staticfiles
        file_server
    }
    handle {
        reverse_proxy 127.0.0.1:18080
    }
}
CADDY
    chmod 644 "$site"
    cp -a "$main" "$run/Caddyfile.next"
    printf '\nimport %s\n' "$site" >> "$run/Caddyfile.next"
    caddy validate --config "$run/Caddyfile.next" --adapter caddyfile
    cmp "$run/Caddyfile.before" "$main"
    cat "$run/Caddyfile.next" > "$main"
    if ! systemctl reload caddy; then
        cat "$run/Caddyfile.before" > "$main"
        fail 'Caddy reload не прошёл, исходный файл возвращён'
    fi
}

main() {
    action=$1; sha=$2; id=$3; digest=${4:-}
    [[ $sha =~ ^[0-9a-f]{40}$ && $EUID == 0 ]]
    release="$app/releases/$sha"
    js="$release/frontend/staticfiles/solve-board/dist/solve-board.js"
    cd /
    if [[ $action == audit ]]; then audit; return; fi
    [[ $id =~ ^[0-9]{8}-[0-9]{2}$ ]]
    run="$backups/move-$id"
    cache="/var/cache/edtech-stage-move-$id"
    payload="$run/payload"
    if [[ $action == target ]]; then target; return; fi
    exec 9>/run/lock/edtech-stage-deploy.lock
    flock -n 9 || fail 'Выполняется релиз или перенос'
    case "$action" in
        prepare) prepare ;;
        prepared) prepared ;;
        freeze) freeze ;;
        frozen) stopped; absent "$run/sealed"; test -f "$run/complete"; sha256sum "$payload/SHA256SUMS" | cut -d' ' -f1 ;;
        receive)
            target
            if [[ ! -d $backups ]]; then mkdir -m 700 "$backups"; fi
            [[ $(stat -c '%u:%a' "$backups") == 0:700 ]]
            if [[ ! -d $run ]]; then mkdir -m 700 "$run"; fi
            [[ $(stat -c '%u:%a' "$run") == 0:700 ]]
            absent "$run/ready" ;;
        validate) validate ;;
        restore) restore ;;
        ready) ready ;;
        seal) stopped; test -f "$run/complete"; touch "$run/sealed" ;;
        sealed) stopped; test -f "$run/sealed" ;;
        activate)
            ready
            systemctl enable --now edtech-stage-django.service edtech-stage-go.service
            smoke http://127.0.0.1:18080
            echo 'LOCAL OK: проверьте настройки DNS перед publish' ;;
        publish) publish ;;
        verify)
            ready
            audit
            curl --resolve "$domain:443:127.0.0.1" -fsS --max-time 10 "https://$domain/health" |
                grep -Eq '"status"[[:space:]]*:[[:space:]]*"ok"'
            smoke "https://$domain"
            [[ $(curl -fsS --max-time 40 "https://$domain/static/solve-board/dist/solve-board.js" | sha256sum | cut -d' ' -f1) == "$(sha256sum "$js" | cut -d' ' -f1)" ]]
            echo 'HTTPS OK' ;;
        abort)
            [[ $(cat "$marker") == "$id $sha" ]]
            absent "$run/sealed"
            systemctl enable --now edtech-stage-django.service edtech-stage-go.service
            smoke http://127.0.0.1:18080
            mv -T "$marker" "$run/aborted" ;;
        *) fail 'Неизвестный режим' ;;
    esac
}
if [[ ${BASH_SOURCE[0]:-} == "$0" || -z ${BASH_SOURCE[0]:-} ]]; then main "$@"; fi
