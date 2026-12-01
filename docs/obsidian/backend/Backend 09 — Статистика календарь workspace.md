---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-01
---

# Статистика календарь workspace


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

## Сводка преподавателя


Django `overview_ui` → GET `/teacher/overview` → `TeacherDashboard()` → `assignments/attempts/teacher_students`.

`pending` — число назначений, у которых **последняя** попытка submitted. Если работу открыли заново и появился draft, старая сдача перестаёт считаться ожидающей проверки в этом счётчике. `activity` — **все** submitted/reviewed попытки по submitted_at за 7 московских дней включая сегодня, с заполнением дней с нулём. Это разные множества, их числа не обязаны совпадать. Ответ `{pending,activity:[{day,count}]}`.

## ДЗ преподавателя


GET `/teacher/homework?tab=...&student_id=...&before_id=...&limit=...`. По умолчанию deliveries, limit20. Обработчик проверяет enum, параметры, teacher; SQL дополнительно активного пользователя и связь с фильтруемым учеником. Пустой ответ настоящий `{total:0,next_before_id:null,rows:[]}`.

| tab | Единица страницы / условие |
| --- | --- |
| deliveries |Выдача distribution_id. Фильтр student выбирает подходящие выдачи, но возвращает **всех доступных получателей этих выдач**, не только выбранного. |
| active |Назначение active, срок не истёк, последняя попытка отсутствует или draft. |
| completed |Назначение не active **или** просрочено **или** последняя попытка submitted/reviewed. |
| review |Последняя попытка submitted. |
| reviewed |Последняя попытка reviewed. |
| lesson |Назначение active, срок не истёк, **реально существует** последняя попытка draft; пустой начатый draft тоже подходит. Фильтрация в SQL до пагинации. |

`total` вычисляется до before_id и limit: число выдач в deliveries, назначений в остальных. Для выдачи ключ — максимальный ID назначения **с учётом уже невидимых участников**, чтобы удаление связи не сдвигало выдачу между страницами. SQL сначала выбирает buckets, берёт limit+1, потом разворачивает details. Поэтому одна страница 20 выдач может содержать больше 20 rows.

Row: id назначения, worksheet_id, student_id, student_name, worksheet_title, subject, distribution_id, due_at, status, optional attempt_status/attempt_id/submitted_at, can_remind, progress. Progress saved — непустой text либо непустое значение JSON data, total — количество строк ответов последней попытки. Нет попытки →progress=null. Это «сохранено», не «правильно» и не признак содержательного решения.

SQL can_remind проверяет numeric Telegram ID, согласие, активного ученика, active назначения, неистёкший срок и отсутствие попытки либо последний draft. Go дополнительно требует настроенного бота. Endpoint remind всё проверяет повторно; значение кнопки не выдаёт разрешение.

## Статистика: одно множество для всех показателей


Django `statistics_ui/people_ui/overview_ui` → GET `/results/summary` → `GetResultSummary()` в одном SQL-statement → JSON. Параметры from/to — включительные **даты сдачи по Москве**, не публикации; student_id только teacher и активный связанный ученик; limit1…100 default30.

Видимые назначения: student — все свои; teacher — свои назначения текущим активным связанным ученикам. В eligible только reviewed с result_published_at. **Все опубликованные попытки**, не только последняя/лучшая; closed/cancelled назначения из этого множества не исключаются.

| Поле | Расчёт |
| --- | --- |
| summary.count |Число eligible попыток, даже при нулевом максимуме. |
| score / maximum |Сумма оценённых позиций и соответствующих max_score, десятичные строки. |
| percent |Округлённые `100*sum(score)/sum(maximum)`; при 0 максимума null. **Не среднее процентов попыток.** |
| by_student |Те же метрики по ученикам, только teacher; count — попытки. |
| by_task_number |Предмет/экзамен/номер, count — **число оценённых позиций**, не попыток. Текущие метаданные задачи через закреплённую версию; неизвестный номер null. |
| correct |Число позиций is_correct=true; частичный ручной балл сюда не входит. |
| timed |Опубликованные попытки с had_deadline=true. |
| on_time |had_deadline=true и is_late=false. |
| timing_unknown |had_deadline IS NULL; старые результаты с неизвестной историей срока. |
| history |Попытки по submitted_at↓, id↓; только эта часть ограничена cursor/limit. |
| recent |До 10 попыток с maximum>0 для student или teacher с student_id; порядок в ответе хронологический. У общего teacher без фильтра пусто. |
| daily |До 30 **дат с данными**, не обязательно последние 30 календарных дней; группировка дата/предмет, отношение сумм. Пустые даты не добавляются. |
| weekly |До 8 недель с данными; неделя начинается по date_trunc Monday МСК; on_time/late по сохранённому is_late среди timed. |

Пример: попытки 1/1 и 1/9 дают общие 2/10=20%, а не `(100%+11%)/2`. Курсор Base64URL строки `submitted_at UTC RFC3339Nano|attemptID`; SQL получает limit+1, Go убирает лишнюю и выставляет next_cursor, без продолжения `""`. Курсор не подписан и не даёт прав: доступ и фильтры заново применяются сервером. Показатели не сокращаются до страницы истории.

После изменения due_at submitted_at/had_deadline/is_late не пересчитываются; текущий срок больше не участвует в timed/on_time/weekly. Миграция 19 помечает старые сданные is_late=true как had_deadline=true: это доказуемо. Остальные старые попытки остаются NULL и не попадают в статистику своевременности; timing_unknown и предупреждение Django объясняют неполные данные. Новая сдача без срока получает false и тоже не входит в timed, но не считается неизвестной. Это фиксация факта и своевременности, не полный аудит прежнего значения due_at.

## Календарь


GET `/teacher/lessons` или `/student/lessons` требует from/to: московские даты, **from включительно, to исключительно**, диапазон>0 и≤31 дня. SQL выбирает занятия по **start_at**, не по пересечению интервалов: начавшееся до from, но продолжающееся после, сюда не попадёт. Сортировка start_at,id↑.

Teacher GET `/{id}` видит своё занятие; student получает только список своих lesson_participants при активной связи. Student-ответ содержит имя учителя, не полный состав группы.

POST/PUT teacher: `{title,start_at,end_at,student_id,group_id,expected_revision?}`. Название 1…120 без NUL, RFC3339-время приводится в UTC/микросекунды, конец позже начала, выбран ровно один получатель. При POST expected_revision **не передаётся**; у нового занятия revision1. При PUT обязательна текущая положительная revision, блокировка строки, конфликт 409 с отдельным понятным сообщением.

Получатели — снимок активных связанных учеников на создание/смену адресата. Если при переносе занятия student/group **не изменился**, прежний lesson_participants сохраняется, даже если группа уже архивная или состав поменялся. При смене адресата его доступность и состав проверяются заново. Все записи фиксируются транзакционно.

Нет проверки пересечения занятий и отдельных delete/cancel endpoint. Изменение расписания не меняет deadlines домашних работ: это разные сущности. Фронт объединяет их на календаре отдельными запросами.

## Рабочее пространство


Django `workspace_ui` → `/teacher/workspace/items` → [workspace.go](../../../backend/cmd/server/workspace.go) → `teacher_workspace_items`. Доступ только owner teacher. Список принимает before_id/limit и возвращает **массив метаданных без content**; detail возвращает content или file. Данные других владельцев 404.

| kind | content | Ограничение |
| --- | --- | --- |
| note / document |`{text:"..."}` |До 30000 символов; plain text. Разница типов пока организационная, не полноценный редактор .docx. |
| table |`{rows:[["Тема","Статус"],["Графики","Готово"]]}` |1…40 строк, 1…10 столбцов, прямоугольная; ячейка≤250, без CR/LF. Формул и вычисления нет. |
| file |Через upload, content отсутствует |PDF/PNG/JPEG до 5 МиБ, bytes в PostgreSQL. |

Title непустой≤150, без управляющих символов. POST JSON без expected_revision; PUT с текущей положительной expected_revision, неизменным kind. При конфликте 409; успешный PUT +1. Для file PUT меняет только название, bytes сохраняет. Общего DELETE и совместного редактирования нет.

Upload: multipart title/file, тело≤5 МиБ+64 КиБ на обрамление. Go нормализует basename, определяет MIME по bytes, проверяет расширение. PDF должен закончиться `%%EOF`; **полного разбора PDF нет**. Для изображения проверяется DecodeConfig, но не полный Decode и не размеры в пикселях. Это строже фото ответа по заголовку, но слабее изображения доски. Недопустимый тип 415, размер 413. file_size вычисляется БД из bytes.

Download проверяет владельца, возвращает исходные bytes, no-store/nosniff и Content-Disposition attachment с безопасным именем. DATA_ROOT/UPLOAD_DIR не используются: это третья независимая схема хранения файлов.

Источники: [homework.go SQL](../../../backend/internal/db/homework.go), [dashboard.go](../../../backend/internal/db/dashboard.go), [result_summary.go](../../../backend/internal/db/result_summary.go), [lessons.go](../../../backend/internal/db/lessons.go), [workspace.go SQL](../../../backend/internal/db/workspace.go).

## Прямая ссылка на выдачу и напоминание

`GET /teacher/homework?distribution_id=<UUID>` возвращает все доступные назначения одной выдачи. Разрешён только tab=deliveries (или отсутствие tab), нельзя student_id/before_id/limit. Некорректный UUID/комбинация →400, отсутствующая/чужая выдача →404. `total=1`, `next_before_id=null`; номер страницы общего списка не участвует.

Django сначала получает выбранное assignment, затем exact distribution и проверяет, что выбранный ID есть среди получателей. Статусы/дедлайны/прогресс рисуются по каждой строке. `GET /assignments/{id}` теперь тоже содержит последнюю `attempt_id/attempt_status`, progress и can_remind; учитель получает допустимость действия даже без открытия списка, ученику всегда false. Нет попытки → ID/статус опущены, progress отсутствует/null.
