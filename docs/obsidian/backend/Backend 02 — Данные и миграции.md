---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-01
---

# Данные и миграции


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

## Главная цепочка ID


```mermaid
erDiagram
    tasks ||--o{ task_versions : versions
    task_versions ||--o{ task_artifacts : materials
    worksheets ||--o{ worksheet_items : positions
    task_versions ||--o{ worksheet_items : pinned_version
    worksheets ||--o{ assignments : assigned_copy
    assignments ||--o{ attempts : attempts
    attempts ||--o{ attempt_answers : answers
    worksheet_items ||--o{ attempt_answers : answered_position
    attempts ||--o{ board_links : boards
    boards ||--|| board_links : access_link
    boards ||--o{ board_operations : receipts
    boards ||--o{ board_files : images
    users ||--o{ teacher_students : teaching_links
    groups ||--o{ group_members : roster
    lessons ||--o{ lesson_participants : recipients
    users ||--o{ teacher_workspace_items : owns
```

| ID | Что идентифицирует | С чем нельзя путать |
| --- | --- | --- |
| `task.id` | Задачу по URL источника. | Не ID версии. |
| `task_versions.id` | Конкретную версию условия и эталона. | Не номер задания экзамена. |
| `worksheet.id` | Вариант одного преподавателя. | Не выдачу ученику. |
| `worksheet_item.id` | Позицию внутри варианта. | Не задачу банка: одну версию можно включить несколько раз. |
| `distribution_id` | UUID одной операции выдачи ученику/группе. | Не ID назначения; группа получает много назначений с одним UUID. |
| `assignment.id` | Выдачу конкретному ученику. | Не попытку: у выдачи может быть несколько попыток. |
| `attempt.id` | Одну попытку одного назначения. | Не `attempt_no`: номер начинается заново внутри назначения. |
| `board.id` | Сцену; доступ определяется связью с попыткой. | Не пользовательскую «свободную» доску. |
| `artifact.id` | Материал конкретной версии задачи. | Не имя локального файла и не ID изображения Excalidraw. |

## Исходная предметная схема до миграции 000019 включительно


Все таблицы расположены в PostgreSQL; полный DDL — [migrations](../../../backend/internal/db/migrations/). Здесь перечислены поля и дополнительные правила, которые нужны для чтения кода. `created_at/updated_at` — время создания/изменения там, где они есть.

| Таблица | Поля и назначение | Ключевые ограничения |
| --- | --- | --- |
| `tasks` | `id,source_url,source_site,subject,task_number,year,exam_type,task_type,metadata,current_version_id,created_at,updated_at` | URL уникален; текущая версия — FK на `task_versions`. Самого текста и ответа в этой таблице уже нет. |
| `task_versions` | `id,task_id,content_text,answer,solution,content_hash,version_number,created_at,condition_html` | Уникальны `(task_id,content_hash)` и `(task_id,version_number)`. После INSERT **и UPDATE** триггер назначает эту версию текущей в `tasks`. |
| `task_artifacts` | `id,task_version_id,type,artifact_key,file_path,status,created_at,updated_at,external_url,original_filename,mime_type,file_size,checksum,storage_type,error_message` | Уникальна тройка версия/тип/ключ. Статусы `pending/done/failed/abandoned/external`, хранилище `local/s3/external`; `done` требует источник. S3 разрешён в схеме, реализации S3 здесь нет. |
| `users` | `id,email,password_hash,name,role,grade,status,created_at,updated_at,username,telegram_id,telegram_username,telegram_reminders,auth_version,password_reset_hash,password_reset_expires_at,password_reset_requested_at` | Email уникален без учёта регистра; username, Telegram ID и reset hash уникальны, когда не NULL. Роль БД допускает admin, публичная регистрация/вход работают только teacher/student. Класс NULL или 1…12. |
| `teacher_students` | `teacher_id,student_id,status,joined_at,phone,telegram,program,note,avatar_color` | PK — пара teacher/student, не одинаковые ID; связь `active/removed`. Контакты принадлежат связи. |
| `groups` | `id,teacher_id,name,subject,status,created_at,exam` | Статус `active/archived`, экзамен `""/oge/ege`; один владелец. |
| `group_members` | `group_id,student_id,joined_at` | PK пара; существование FK само по себе не доказывает правильную роль и активную связь — это проверяет Go/SQL операций. |
| `invitations` | `id,teacher_id,group_id,invitee_email,token_hash,status,expires_at,accepted_by,accepted_at,created_at` | Одноразовый SHA-256 хеш уникален; `pending/accepted/revoked`. Для accepted обязательны получатель и время. Просрочка проверяется временем, отдельного статуса expired нет. |
| `worksheets` | `id,teacher_id,title,subject,status,created_at,published_at,updated_at,max_attempts,revision` | `draft/published/archived`, лимит попыток >0; публикация требует timestamp. Ревизию увеличивает BEFORE UPDATE-триггер. |
| `worksheet_items` | `id,worksheet_id,task_version_id,position,max_score,settings,content_snapshot,answer_snapshot,solution_snapshot,task_type_snapshot,exam_part_snapshot` | Позиция >0; уникальны `(worksheet_id,position)` с отложенной проверкой и `(id,worksheet_id)`; баллы NUMERIC(6, 2) ≥0, settings — JSON-объект. |
| `assignments` | `id,worksheet_id,student_id,assigned_by,group_id,distribution_id,due_at,status,assigned_at,max_attempts,feedback_mode` | `active/closed/cancelled`; уникальны `(distribution_id,student_id)` и `(id,worksheet_id)`. Обратная связь `teacher_review/immediate`. |
| `attempts` | `id,assignment_id,worksheet_id,attempt_no,status,started_at,submitted_at,result_published_at,is_late,had_deadline` | Составной FK гарантирует вариант назначения; уникальный номер попытки, не больше одного draft на назначение; статусы и timestamps согласованы CHECK. |
| `attempt_answers` | `id,attempt_id,worksheet_id,worksheet_item_id,part_key,answer_text,answer_data,is_correct,score,grade_status,answer_revision,graded_revision,graded_by,teacher_comment,updated_at` | `part_key` всегда `""` — один ответ на позицию. Составные FK удерживают попытку и позицию в одном варианте. Pending без оценки; auto/manual требуют оценку и `graded_revision=answer_revision`. |
| `boards` | `id,owner_id,snapshot,snapshot_seq,created_at,updated_at,element_versions,history_floor` | snapshot — массив; seq ≥0; floor от 0 до seq; element_versions — объект. Владелец — ученик; доступ через board_links. |
| `board_links` | `board_id,attempt_id,worksheet_id,worksheet_item_id` | Один board на пару attempt/item, NULL считается равным NULL. NULL item означает общую доску первой части. |
| `board_operations` | `id,board_id,seq,op_id,author_id,created_at,base_seq,payload_digest` | op_id UUID уникален **глобально**, seq — в пределах доски; base_seq < seq; digest 32 байта. Полного payload после миграции 12 больше нет. |
| `board_files` | `board_id,file_id,mime,content` | PK board/file; PNG/JPEG; bytes 1…2 МиБ. Суммарные лимиты проверяются при записи. |
| `lessons` | `id,teacher_id,title,start_at,end_at,student_id,group_id,revision` | Конец позже начала; ровно один получатель student/group; revision начинается с 1. |
| `lesson_participants` | `lesson_id,student_id` | Снимок участников, PK пара. Состав группы не вычисляется заново при каждом просмотре. |
| `teacher_workspace_items` | `id,teacher_id,kind,title,content,file_name,file_mime,file_data,file_size,revision,created_at,updated_at` | `note/document/table/file`; для file только bytes и метаданные, для остальных content JSON-объект. `file_size` вычисляет PostgreSQL. |
| `telegram_auth_proofs` | `hash,expires_at` | 32-байтовая подпись — PK; повторное успешное использование запрещено. |

## Три SQL-функции, меняющие смысл поведения


1. `update_current_version()` (миграция 02): после вставки/обновления версии меняет `tasks.current_version_id`. Поэтому повторный импорт старого содержимого способен сделать старую версию текущей; `MAX(version_number)` и «текущая» — не всегда одно и то же.
2. `bump_worksheet_revision()` (11): любой UPDATE строки варианта повышает ревизию. Один атомарный запрос сохранения с публикацией делает два UPDATE и может увеличить её на **2**. Клиент берёт возвращённую ревизию, не прибавляет 1 самостоятельно.
3. `task_exam_part()` (10, уточнена 13): сначала числовое `metadata.exam_part=1/2`; затем ОГЭ math №1–19 → часть 1, №20–25 → часть 2; ЕГЭ informatics №1–23 → часть 1, №24–27 → часть 2. Для другого набора — NULL. От этого зависит наличие и разделение досок.

## Миграции по порядку


| № | Что добавляет / меняет | Что теряется при down |
| --- | --- | --- |
| 01 | Первоначальная плоская `tasks`. | Вся таблица задач. |
| 02 | Версии, артефакты, текущая версия, триггер; перенос текста из tasks. | Версии и артефакты; в tasks остаётся только текущая версия. |
| 03 | Метаданные/статусы артефактов, уникальные номера версий. Up также удаляет дубли version_number с меньшим ID. | Эти метаданные и ограничение; это не безопасное восстановление дублей. |
| 04 | Пользователи и связи teacher/student. | Аккаунты и связи. |
| 05 | Группы и состав. | Группы и состав. |
| 06 | Приглашения. | Приглашения. |
| 07 | Варианты, позиции, снимки. | Варианты и позиции. |
| 08 | Назначения, попытки, ответы. | Вся история выполнения. |
| 09 | Лимиты попыток и is_late; пересчёт исторической просрочки по сохранённым срокам. | Лимиты и флаг опоздания. |
| 10 | Части экзамена, доски, связи и журнал операций. | Доски и журнал. |
| 11 | Ревизия варианта и триггер. | Счётчики ревизии. |
| 12 | Поэлементные ревизии, floor, ограниченные квитанции, PNG/JPEG. | Файлы досок, image-элементы, квитанции; payload из хешей восстановить нельзя. |
| 13 | HTML условия и части ЕГЭ. | HTML; вычисление новых частей ЕГЭ исчезает, уже сохранённые снимки части сохраняются. |
| 14 | Режим раскрытия автоматического результата. | Настройки режима. |
| 15 | Занятия и снимок участников. | Расписание. |
| 16 | Workspace. | Все пользовательские материалы workspace. |
| 17 | Логин, Telegram, auth_version и восстановление. | Эти настройки, подписи и reset-состояние. |
| 18 | Контакты/заметки связи и exam группы. | Эти поля. |
| 19 | attempts.had_deadline; доказуемый backfill только сданных is_late=true. | Удаление нового столбца. |

Миграции `000020`–`000032` добавляют комнаты уроков, операции напоминаний, PPTX на досках, учебный журнал, подключение Google Calendar, CRM и журнал импорта. Они также уточняют уникальность заданий комнаты и добавляют учебные условия, отметки удаления вариантов и аккаунтов, обложки и детали расходов. Точные файлы перечислены в `source-manifest.json`. [Новые объекты и порядок обновления](../../quick-vps-release.md#4-обновление-схемы-до-32).

Это описание файлов, **не поручение применять или откатывать миграции**. Go сам их не запускает. Схема реальной БД и состояние VPS в этой задаче не исследовались.

## Где гарантии, а где соглашения


FK не проверяет роль пользователя, активность связи, принадлежность объекта, допустимость оценки относительно максимума или соответствие предмета задаче. Эти правила реализованы в операциях Go/SQL. Прямое изменение таблиц обходит часть правил.

`learningTx()` проверяет активного участника и запускает действие в одной транзакции. `assignmentForActor()` блокирует назначение и проверяет участника/владельца; `attemptForActor()` затем блокирует попытку. Благодаря этому сохранение ответа, сдача, проверка и изменение доски не фиксируют несовместимые переходы одной попытки одновременно. Обычный уровень транзакции — настройка PostgreSQL по умолчанию; подбор задач отдельно использует read-only Repeatable Read.

Основные индексы обслуживают владельца + убывающий ID, участников, версии и статусы. JSON GIN есть на `tasks.metadata`, но наличие индекса не доказывает производительность конкретного выражения; планы запросов здесь не измерялись.

## Миграция 000019: историческая своевременность

[up](../../../backend/internal/db/migrations/000019_submission_deadline.up.sql) добавляет nullable `attempts.had_deadline BOOLEAN`. `NULL` — нет достоверной истории, `false` — на момент новой сдачи срока не было, `true` — был. Backfill заполняет true только сданным is_late=true; текущие assignments.due_at не используются для догадок. [down](../../../backend/internal/db/migrations/000019_submission_deadline.down.sql) удаляет только новый столбец.

Сначала применить отсутствующую миграцию, затем запускать новый сервер: SubmitAttempt/GetResultSummary требуют столбец. Старый сервер совместим с добавленным nullable столбцом, но новые сдачи в нём останутся с NULL. После down новый сервер несовместим. В этой задаче миграция проверена и применена **только к отдельной временной тестовой БД**, не к рабочей/VPS.
