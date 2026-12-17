#!/usr/bin/env bash
# Git Bash. Existing team8 installation, unchanged schema and Python dependencies.
set -euo pipefail
export SHELL=/usr/bin/bash
cd "$(git rev-parse --show-toplevel)"
plan=false
sha=
while (($#)); do
    case "$1" in
        --plan) plan=true ;;
        --sha) sha=${2:?Full SHA required}; shift ;;
        *) echo "Unexpected option $1" >&2; exit 2 ;;
    esac
    shift
done
[[ $sha =~ ^[0-9a-f]{40}$ && $(git cat-file -t "$sha") == commit ]]
git cat-file -e "$sha:backend/cmd/server/main.go"
git cat-file -e "$sha:frontend/solve-board/package-lock.json"
echo "team8 via ssh lentium, /work/lentium, SHA=$sha. No DNS, migrations or live switch."
$plan && exit 0
remote=(ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes lentium)
old=$("${remote[@]}" -n 'sudo -n cat /work/lentium/config/release')
[[ $old =~ ^[0-9a-f]{40}$ && $sha != "$old" ]]
paths=(backend/internal/db/migrations frontend/requirements.txt)
if git cat-file -e "$old:ops/team8" 2>/dev/null; then
    paths+=(ops/team8/lentium/config ops/team8/team8_settings.py)
else
    [[ $old == 4a6f559d531bd4f49206d5fe5be96f60b80aaf86 ]] || exit 1
fi
git diff --exit-code --stat "$old" "$sha" -- "${paths[@]}" || {
    echo 'Schema, Python or runtime change requires a separate plan.' >&2; exit 1
}
read -rp "Approved release $old -> $sha? Type the target SHA: " answer
[[ $answer == "$sha" ]]
work=$(mktemp -d)
if [[ -n ${MSYSTEM:-} ]]; then work=$(cygpath -am "$work"); fi
echo "Build directory: $work"
git archive "$sha" backend frontend | tar -xf - -C "$work"
(
    cd "$work/backend"
    mkdir ../bin
    export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
    go build -mod=readonly -trimpath -o ../bin/edtech-server ./cmd/server
    go build -mod=readonly -trimpath -o ../bin/kompege ./cmd/kompege
    cd ../frontend/solve-board
    npm ci --no-audit --no-fund
    npm test
    npm run build
)
tar --force-local --exclude=node_modules -C "$work" -czf "$work/release.tgz" backend frontend bin
digest=$(sha256sum "$work/release.tgz" | cut -d' ' -f1)
incoming=$("${remote[@]}" -n 'sudo -n mktemp /work/lentium/backup/release.XXXXXXXX')
[[ $incoming =~ ^/work/lentium/backup/release\.[a-zA-Z0-9]{8}$ ]]
"${remote[@]}" "sudo -n tee '$incoming' >/dev/null" < "$work/release.tgz"
"${remote[@]}" "sudo -n bash -s -- '$old' '$sha' '$incoming' '$digest'" < ops/team8/install-release.sh
