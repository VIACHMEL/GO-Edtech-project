"""Настройки редактора визитки. Дублирует carddata/*.go — меняй синхронно."""

CARD_PUBLIC_PREFIX = "/v/"
CARD_API_PATH = "/api/v1/teacher/card"
CARD_PAGE_PATH = "/teacher/card/"

BLOCK_TYPES = [
    ("hero",     "Шапка"),
    ("about",    "Обо мне"),
    ("results",  "Результаты"),
    ("reviews",  "Отзывы"),
    ("contacts", "Контакты"),
    ("gallery",  "Галерея"),
    ("cta",      "Кнопка действия"),
]

PALETTES = [
    ("light", "Светлая"),
    ("dark",  "Тёмная"),
    ("warm",  "Тёплая"),
]

FONTS = [
    ("sans",  "Без засечек"),
    ("serif", "С засечками"),
]

ACTION_SAVE      = "save"
ACTION_PUBLISH   = "publish"
ACTION_UNPUBLISH = "unpublish"
ACTION_DELETE    = "delete"