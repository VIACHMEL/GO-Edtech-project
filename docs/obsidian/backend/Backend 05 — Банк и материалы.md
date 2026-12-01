---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-01
---

# Банк и материалы


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

## Как задача доходит до браузера


```mermaid
flowchart LR
    T["tasks: происхождение и current_version_id"] --> V["task_versions: текст + HTML + эталон"]
    V --> Q["TaskConditions: HTML + локальные done-артефакты"]
    Q --> P["PresentCondition: разрешённые теги и защищённые URL"]
    P --> J["Публичная карточка JSON"]
    J --> D["Django / компонент условия"]
```

Источники: [teacher.go](../../../backend/cmd/server/teacher.go), [task_catalog.go](../../../backend/internal/db/task_catalog.go), [task_pick.go](../../../backend/internal/db/task_pick.go), [task_conditions.go](../../../backend/internal/db/task_conditions.go), [materials.go](../../../backend/internal/boardhttp/materials.go).

## Два режима чтения банка


`GET /teacher/tasks` требует teacher. Общие параметры: subject, year, task_number, task_type, limit; числа неотрицательные, limit1…100, по умолчанию 20.

| Режим | Выборка | Ответ |
| --- | --- | --- |
| Без `view=catalog` | `ListTasks`, случайные текущие версии `ORDER BY RANDOM()`. | Массив карточек; exam_type/difficulty/sort/id/before_id в этой ветке не применяются. |
| `view=catalog` | `ListTaskCatalog`, фильтры до пагинации. | `{tasks,next_before_id}`, пустой курсор null. |

В каталоге дополнительно exam_type `oge/ege`, difficulty `base/advanced/high/unknown`, id для точного поиска, before_id для продолжения. Одновременно id и before_id нельзя. Sort:

| sort | Реальный порядок и курсор |
| --- | --- |
| пусто / id | ID ↓; продолжение id < before_id. |
| number | Номер ↑, ID ↓; сравнение пары `(task_number,-id)`. |
| difficulty_asc | Ранг сложности ↑, ID ↓. Ранги base1/advanced2/high3/unknown4. |
| difficulty_desc | Ранг ↓, ID ↓; **unknown в начале**, так как его ранг 4. |
| added | created_at ↓, ID ↓. |

Курсор хранит ID последней карточки; SQL по нему восстанавливает поле сортировки. Берётся limit+1, лишняя карточка убирается. Изменение/удаление карточки курсора может изменить продолжение: это не замороженный снимок каталога между запросами.

Публичная карточка: `{id,current_version_id,subject,task_number,year,exam_type,difficulty,task_type,content_text,source_site,source_url,condition_html,materials,related_block?}`. **answer, solution и parser metadata не выдаются**. difficulty читается из metadata, неизвестное →unknown; это не оценка модели. `related_block` добавляется только при доказуемой связи; подробный алгоритм ниже.

## Автоматический подбор


`POST /teacher/tasks/pick`:

```json
{"subject":"math","exam_type":"oge",
 "requirements":[{"task_number":1,"difficulty":"base","count":2},
                 {"task_number":2,"difficulty":"","count":1}],
 "exclude_task_ids":[123]}
```

Разрешены math/informatics и oge/ege. Requirements 1…100, номер 1…1000, count1…100, всего ≤100 задач; исключений ≤200 положительных ID. Пустая difficulty означает любой уровень, unknown — только неизвестный.

1. Открывается read-only Repeatable Read: все группы видят согласованный набор банка.
2. Сначала обрабатываются группы с конкретной сложностью, затем wildcard. Так свободный подбор не забирает единственные задачи нужной сложности.
3. Каждая группа выбирается случайно по предмету/экзамену/номеру/сложности и исключённым task ID.
4. Выбранные ID сразу добавляются в exclude следующих групп; повторы между группами не допускаются.
5. Порядок групп в ответе сохраняется как во входе. `{task_number,difficulty,count,missing,tasks}`: missing честно показывает дефицит. Успешный HTTP200 не гарантирует заполнения квоты.

Подбор не сохраняет вариант, не выдаёт ДЗ и не удерживает задачи за пользователем. Сохранение закрепляет версии отдельным запросом конструктора. Связанные блоки 19–21/1–5 как единый набор сейчас этим алгоритмом не подбираются.

## Версия и представление условия


`TaskConditions(versions)` читает `condition_html` выбранных версий и только артефакты `status=done AND storage_type=local`: attachment, либо image/svg с ключом `image_*`. Внешние ссылки, pending/failed, preview/tikz и `sub_*` этим путём не попадают в условие.

`PresentCondition()` строит материалы `{name,url,inline}`. Для image PNG/JPEG/GIF/WebP inline=true. SVG сохраняется, но отдаётся скачиванием, inline=false. Если имени нет, используется «Рисунок …» по ключу.

HTML разбирается деревом. Текст экранируется; script/style/iframe/object/template/svg и опасные аннотации выкидываются вместе с поддеревом. Сохраняется ограниченный набор абзацев, списков, таблиц, кода и MathML. Атрибуты удаляются, кроме `math display=block`, табличных colspan/rowspan1…100. Классы, обработчики событий, style и исходные URL не переносятся.

Картинка в HTML сопоставляется **по порядку img** с `image_1`, `image_2`… и получает защищённый URL локального артефакта. Если подходящего raster нет, вставляется «[рисунок см. в материалах]». Это не восстановление потерянного изображения. Materials возвращаются списком вместе с HTML; дополнительное устранение визуального дублирования делает компонент фронта. Go не обещает, что каждый произвольный импортированный формат сохранён без потерь.

Если condition_html пуст, HTML не создаётся из content_text внутри PresentCondition; текстовый fallback использует потребитель. Решалка и review связывают материалы с **закреплённой task_version**, но HTML/артефакты читают из неё при запросе, а не из отдельной HTML-копии в worksheet_items.

## Выдача байтов материала


- В каталоге: `GET /teacher/task-versions/{version}/materials/{artifact}` — действующая сессия и роль teacher.
- В попытке: `GET /attempts/{attempt}/items/{item}/materials/{artifact}` — сначала `AttemptItemVersion` проверяет доступ к попытке, наличие этой позиции и соответствие варианту.
- Затем artifact обязан принадлежать выбранной версии и пройти фильтр TaskConditions. Подмена ID другого файла не даёт доступ.

`serveMaterial()` требует локальный относительный путь, открывает файл через `os.OpenRoot(DATA_ROOT)`, проверяет regular file. Внутренний путь не возвращает. Raster отдаёт с MIME; остальное — octet-stream + attachment с безопасным basename. Заголовки `nosniff`, `CSP default-src 'none'; sandbox`, CORP same-origin, no-store. Отсутствующий файл/корень →404, а не вымышленная картинка.

## Вопросы, на которые код отвечает «нет»


В каталоге нет полнотекстового поиска `q`, related_block и общих материалов блока. Строка «диапазон 19–21» в Django не доказывает связь по происхождению. Экзамен/предмет в фильтре не доказывают полноту банка; целевые 270 задач — квота MVP, не измеренный размер БД. Реальное наполнение и визуальная проверка всего банка здесь не выполнялись.

## Связанный набор: откуда common_text и ID

`publicTasks()` → `TaskRelatedBlocks()` в [task_blocks.go](../../../backend/internal/db/task_blocks.go). Только ЕГЭ/информатика 19–21 и ОГЭ/математика 1–5. Это один дополнительный запрос на всю страницу, включая поиск по единственному ID.

1. `taskBlock()` берёт составной ключ `source_site + subject + exam_type + related_block_id` из metadata. Общий текст — `related_block_common_text`. Сам номер/название раздела ничего не связывает.
2. Для старого КЕГЭ допустим только URL `https://kompege.ru/api/v1/task/<positive_id>` у №19, тот же URL + `#20`/`#21` у соответствующих дочерних задач. Общий текст — content_text №19.
3. SQL догружает текущие версии всех кандидатов по ключам/URL, даже вне страницы. Go заново проверяет полный ключ, отклоняет разные common_text или два задания одного номера, требует непустой common_text и минимум две задачи.
4. Карточки получают одинаковый `related_block: {common_text,tasks:[{id,task_number}]}`, задачи упорядочены по номеру, текущая тоже включена. Это ID tasks, не task_versions. Ответов, решений, storage path и сырых metadata в блоке нет.

Если происхождение старого ОГЭ не сохранено, поле опускается. Частичный достоверный набор из двух задач допустим; отсутствующие номера не создаются. Импорт/восстановление банка не запускались. Общие materials блока и совместимая автозамена в эту реализацию не входят.
