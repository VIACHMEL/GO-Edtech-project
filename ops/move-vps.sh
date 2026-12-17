#!/usr/bin/env bash
# Run from Git Bash. Only the operator's SSH client connects to both hosts.
set -euo pipefail
cd "$(dirname "$0")"
fail() { echo "STOP: $*" >&2; exit 1; }
action=${1:-plan}
old=${OLD_VPS:-201.8.94.39}
new=${NEW_VPS:-}
sha=${MOVE_SHA:-$(git rev-parse HEAD)}
id=${MOVE_ID:-}
valid() { [[ $1 =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*$ ]]; }
valid "$old" && [[ $sha =~ ^[0-9a-f]{40}$ ]] || fail 'Проверьте OLD_VPS и MOVE_SHA'
if [[ -n "$new" ]]; then valid "$new" && [[ $old != "$new" ]] || fail 'Нужны два разных хоста'; fi
opts=(-o StrictHostKeyChecking=yes -o ServerAliveInterval=15 -o ServerAliveCountMax=6)
host() {
    ssh -T "${opts[@]}" "root@$1" "bash -s -- '$2' '$sha' '$id' '${3:-}'" < vps-host.sh
}
echo "Lentium $action   $old -> ${new:-?}   SHA=$sha   MOVE_ID=$id"
[[ -z $id || $id =~ ^[0-9]{8}-[0-9]{2}$ ]] || fail 'MOVE_ID должен иметь вид YYYYMMDD-01'
case "$action" in
    plan) echo 'audit → target → prepare → freeze → copy → restore → activate → publish → verify'; exit 0 ;;
    audit) host "$old" audit; exit ;;
    target|prepare|freeze|copy|restore|activate|publish|verify|abort) ;;
    *) fail 'См. docs/move-vps.md' ;;
esac
[[ -n "$new" && -n "$id" ]] || fail 'Задайте NEW_VPS и MOVE_ID'
if [[ $action == target ]]; then host "$new" target; exit; fi
if [[ $action == verify ]]; then host "$new" verify; exit; fi
read -rp "После согласования введите $action $id: " answer
[[ $answer == "$action $id" ]] || fail 'Отменено'
case "$action" in
    prepare)
        host "$old" audit
        req=$(git show "$sha:frontend/requirements.txt" | base64 | tr -d '\n')
        [[ $req =~ ^[A-Za-z0-9+/=]+$ ]] || fail 'Нет requirements.txt указанного коммита'
        host "$new" prepare "$req" ;;
    freeze)
        host "$new" prepared
        host "$old" freeze ;;
    copy|restore)
        digest=$(host "$old" frozen)
        [[ $digest =~ ^[a-f0-9]{64}$ ]] || fail 'Не получен SHA-256 исходного манифеста'
        if [[ $action == copy ]]; then
            host "$new" receive
            path="/var/backups/edtech-stage/move-$id"
            scp -3 -r -p "${opts[@]}" "root@$old:$path/payload" "root@$new:$path/"
            host "$new" validate "$digest"
        else
            host "$new" restore "$digest"
        fi ;;
    activate)
        host "$new" ready
        host "$old" seal
        host "$new" activate ;;
    publish) host "$old" sealed; host "$new" publish ;;
    abort) host "$old" abort ;;
esac
