#!/usr/bin/env bash
# Offline checks only. No SSH or writes to the running instance.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
for script in deploy.sh ops/*.sh ops/team8/*.sh ops/team8/lentium/*.sh; do
    bash -n "$script"
done
sha=$(cat ops/team8/lentium/config/release)
if bash ops/team8/check-edge.sh invalid; then exit 1; fi
bash deploy.sh --team8 --plan --sha "$sha"
for bad in HEAD 0123456 --yes; do
    if bash deploy.sh --team8 --plan --sha "$bad"; then exit 1; fi
done
if bash deploy.sh --team8 --plan --sha "$sha" --host example.org; then exit 1; fi
if bash deploy.sh --team8 --plan --sha "$sha" --migrate-from 40; then exit 1; fi
python - <<'PY'
from pathlib import Path
for p in Path("ops/team8").rglob("*.py"):
    compile(p.read_bytes(), str(p), "exec")
PY
echo 'Team8 plan and syntax OK'
