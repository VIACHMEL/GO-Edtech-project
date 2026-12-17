#!/usr/bin/env bash
# Synthetic data in two disposable local PostgreSQL 16 containers. No SSH.
set -euo pipefail
cd "$(dirname "$0")/.."
export MSYS_NO_PATHCONV=1
case $(docker context show) in default|desktop-linux) ;; *) echo 'Use local Docker' >&2; exit 1 ;; esac
[[ -z ${DOCKER_HOST:-} ]]
case $(docker context inspect --format '{{.Endpoints.docker.Host}}') in unix://*|npipe://*) ;; *) exit 1 ;; esac
containers=()
cleanup() {
    for cid in "${containers[@]}"; do docker stop "$cid" >/dev/null; done
}
trap cleanup EXIT
for i in 0 1; do
    cid=$(docker run --rm --pull=never --network none -d --tmpfs /var/lib/postgresql/data -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16)
    containers+=("$cid")
    for n in {1..60}; do
        if docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
        sleep 1
    done
    docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres
    docker cp ops/vps-host.sh "$cid:/host.sh"
done
src=${containers[0]}
dst=${containers[1]}
docker exec -i "$src" psql -X -v ON_ERROR_STOP=1 -U postgres <<'SQL'
CREATE ROLE edtech_stage_app LOGIN;
CREATE DATABASE edtech_stage_db OWNER edtech_stage_app;
REVOKE CONNECT ON DATABASE edtech_stage_db FROM PUBLIC;
SQL
cat backend/internal/db/migrations/*.up.sql |
    docker exec -i "$src" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d edtech_stage_db
docker exec -i "$src" bash -s <<'TEST'
source /host.sh
pg psql -X -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
GRANT SELECT ON tasks TO edtech_stage_app;
CREATE TABLE fixture (id bigserial primary key, label text);
ALTER TABLE fixture OWNER TO edtech_stage_app;
INSERT INTO fixture(label) VALUES ('Тест');
SQL
mkdir -p "$data/uploads" "$data/task-data" /payload
echo fixture > "$data/uploads/example file"
echo asset > "$data/task-data/asset"
cd /payload
pg pg_dump -Fc --create -d "$db" >db.dump
inventory >inventory
files >files.sha256
tar -C "$data" -cf storage.tar uploads task-data
printf 'DATABASE_URL=placeholder\nKEY=keep-me\n' >app.env
echo 'test abc' >identity
sha256sum db.dump identity inventory files.sha256 storage.tar app.env >SHA256SUMS
TEST
digest=$(docker exec "$src" sha256sum /payload/SHA256SUMS | cut -d' ' -f1)
docker exec "$src" tar -C / -cf - payload | docker exec -i "$dst" tar -C / -xf -
docker exec -i "$dst" bash -s -- "$digest" <<'TEST'
source /host.sh
run=/test; payload=/payload; id=test; sha=abc; digest=$1
mkdir -m 700 -p "$run" "$config" "$data"
validate
restore_db
test "$(sql "$db" 'SELECT label FROM fixture')" == Тест
test "$(sql "$db" "SELECT has_database_privilege('public',current_database(),'CONNECT')")" == f
grep -qx 'KEY=keep-me' "$config/app.env"
test "$(stat -c %a "$config/app.env")" == 600
tar -C "$data" -xf "$payload/storage.tar"
files > "$run/files"
cmp "$payload/files.sha256" "$run/files"
echo corrupted >> "$payload/storage.tar"
if bash -ec 'source /host.sh; run=/test; payload=/payload; id=test; sha=abc; digest=$1; validate' bash "$digest" >/dev/null 2>&1; then
    echo 'Corruption accepted' >&2; exit 1
fi
echo 'PASS: restore, table counts, grants, files, corrupt archive rejected'
TEST
