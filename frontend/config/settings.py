"""Минимальные настройки только для локального запуска."""

import os
from pathlib import Path

from django.core.management.utils import get_random_secret_key

BASE_DIR = Path(__file__).resolve().parent.parent

# Служебный ключ Django: новый при каждом запуске, не хранится в файлах.
SECRET_KEY = get_random_secret_key()

DEBUG = os.environ.get("DJANGO_DEBUG", "true").lower() == "true"
LANDING_REVIEW_PREVIEW = os.environ.get("LANDING_REVIEW_PREVIEW", "false").lower() == "true"
ALLOWED_HOSTS = os.environ.get("DJANGO_ALLOWED_HOSTS", "localhost,127.0.0.1,[::1]").split(",")
TIME_ZONE = "UTC"
USE_TZ = True
ROOT_URLCONF = "config.urls"
WSGI_APPLICATION = "config.wsgi.application"

INSTALLED_APPS = ["django.contrib.staticfiles"]
MIDDLEWARE = ["django.middleware.csrf.CsrfViewMiddleware", "timezone_ui.BrowserTimezone"]
CSRF_FAILURE_VIEW = "admin_ui.csrf_failure"
DATABASES = {}

TEMPLATES = [
    {
        "BACKEND": "django.template.backends.django.DjangoTemplates",
        "DIRS": [BASE_DIR / "templates"],
        "APP_DIRS": False,
        "OPTIONS":{"libraries":{"task_materials":"condition_filters"},"context_processors":["timezone_ui.timezone_context"]},
    }
]
STATIC_URL = "/static/"
STATICFILES_DIRS = [BASE_DIR / "static"]
STATIC_ROOT = BASE_DIR / "staticfiles"

# Адрес Go-сервера и время ожидания сетевой операции в секундах.
BACKEND_BASE_URL = os.environ.get("GO_API_BASE_URL", "http://127.0.0.1:8080")
BACKEND_TIMEOUT = 3

SESSION_COOKIE_SECURE = os.environ.get("COOKIE_SECURE", "false").lower() == "true"
PASSWORD_RECOVERY_ENABLED = os.environ.get("PASSWORD_RECOVERY_ENABLED", "").lower() == "true"
