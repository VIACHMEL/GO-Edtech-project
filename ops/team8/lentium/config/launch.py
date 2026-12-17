import os
import pwd
import shlex
import sys
from pathlib import Path

base = Path("/work/lentium")
release = (
    base
    / "opt/go-edtech-stage/releases"
    / (base / "config/release").read_text().strip()
)
env = {
    "PATH": "/usr/local/bin:/usr/bin:/bin",
    "HOME": str(base / "home"),
    "LANG": "C.UTF-8",
    "PYTHONDONTWRITEBYTECODE": "1",
}
for line in (base / "etc/edtech-stage/app.env").read_text().splitlines():
    if not line.strip() or line.lstrip().startswith("#"):
        continue
    k, v = line.split("=", 1)
    env[k] = shlex.split(v)[0] if v.startswith(("'", '"')) else v
env.update(
    DATABASE_URL="postgres://edtech_stage_app:"
    + (base / "config/dbpass").read_text().strip()
    + "@127.0.0.1:5432/edtech_stage_db?sslmode=disable",
    DATA_ROOT=str(base / "task-data"),
    UPLOAD_DIR=str(base / "uploads"),
)
domain = "lentium.promodetector.top"
env.update(
    DJANGO_ALLOWED_HOSTS=domain + ",127.0.0.1,localhost",
    DJANGO_SETTINGS_MODULE="config.team8_settings",
    BOARD_ORIGIN="https://" + domain,
    GOOGLE_CALENDAR_REDIRECT_URL="https://"
    + domain
    + "/teacher/calendar/google/callback/",
)
if not (base / "config/live").exists():
    for k in list(env):
        if k.startswith(("GOOGLE_CALENDAR_", "TELEGRAM_")):
            del env[k]
u = pwd.getpwnam("edtechstage")
os.setgroups([])
os.setgid(u.pw_gid)
os.setuid(u.pw_uid)
os.umask(0o077)
if sys.argv[1] == "go":
    os.chdir(release)
    args = [str(release / "bin/edtech-server")]
else:
    os.chdir(release / "frontend")
    args = [
        ".venv/bin/python",
        "-m",
        "gunicorn",
        "--bind",
        "127.0.0.1:18081",
        "--workers",
        "1",
        "--threads",
        "4",
        "config.wsgi:application",
    ]
    if sys.argv[1] == "check":
        args = [".venv/bin/python", "manage.py", "check"]
os.execve(args[0], args, env)
