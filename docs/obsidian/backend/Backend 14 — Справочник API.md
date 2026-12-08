---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-08
---

# Справочник API


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

**126 зарегистрированных шаблонов** из серверного маршрутизатора и модулей.go, accountAPI.register и boardhttp.Register. Условный reverse proxy `/` описан отдельно в заметке 01. Здесь не подсчитаны вымышленные endpoint из предложений документации.

Все пути полные. Обычный приватный API требует Bearer; исключения cookie указаны. `?` у поля означает optional, не часть его JSON-имени. Точные типы/JSON-теги — [[Backend 15 — Структуры данных]]. Источник и ограничения — ссылка «Разбор». Указан нормальный успешный ответ; общие ошибки — [[Backend 01 — Запуск и HTTP]].

## Запуск и HTTP


[[Backend 01 — Запуск и HTTP|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /health` | Публичный →200 `{status:"ok"}`, без проверки БД. | `health` |

## Аккаунт и безопасность


[[Backend 03 — Аккаунт и безопасность|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `POST /api/v1/register` | Публичный; email,username?,password,name,role,grade? →201 ProfileDTO, без token. | `register` |
| `POST /api/v1/login` | Публичный; login?/email?,password →200 `{token}`. | `login` |
| `POST /api/v1/logout` | Bearer если есть; без тела →200 `{ok:true}`. | `logout` |
| `GET /api/v1/me` | Bearer →200 ProfileDTO. | `me` |
| `PUT /api/v1/me` | Bearer; name,grade? →200 ProfileDTO. | `updateProfile` |
| `GET /api/v1/me/account` | Bearer →200 AccountSettings. | `settings` |
| `PATCH /api/v1/me/account` | Bearer; username? и/или telegram_reminders? →200 AccountSettings. | `settings` |
| `POST /api/v1/me/password` | Bearer; current_password,new_password →200 `{token}` новой сессии. | `password` |

## Ученики и группы


[[Backend 04 — Ученики и группы|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/teacher/students/{id}/settings` | Teacher/активная связь →200 StudentCardSettings. | `studentSettings` |
| `PUT /api/v1/teacher/students/{id}/settings` | Teacher/активная связь; частичный StudentCardPatch →200 StudentCardSettings. | `studentSettings` |
| `GET /api/v1/teacher/students/{id}/boards` | Teacher/активная связь →200 массив StudentBoardCard, до 30. | `teacherResources` |
| `GET /api/v1/teacher/groups/{id}/boards` | Teacher/своя группа, включая архив →200 массив StudentBoardCard, до 30. | `teacherResources` |
| `GET /api/v1/teacher/groups/{id}/work` | Teacher/своя группа, включая архив →200 GroupWorkPage, до 20 выдач с recipients; личные статусы/сроки, общего статуса нет. | `teacherResources` |
| `GET /api/v1/teacher/students` | Teacher; q?,status? →200 StudentListResponse. | `teacherList` |
| `GET /api/v1/teacher/groups` | Teacher; q?,status? →200 GroupListResponse. | `teacherList` |
| `POST /api/v1/teacher/groups` | Teacher; name,subject?,exam?,member_ids? →201 id,name,subject. | `groupWrite` |
| `PUT /api/v1/teacher/groups/{id}` | Teacher/своя active; name,subject?,exam? →200 id,name,subject. | `groupWrite` |
| `POST /api/v1/teacher/groups/{id}/members` | Teacher/своя active; student_id →200 ok. | `groupWrite` |
| `DELETE /api/v1/teacher/groups/{id}/members/{student_id}` | Teacher/своя active; без тела →200 ok. | `groupWrite` |
| `POST /api/v1/teacher/groups/{id}/archive` | Teacher/своя active; без тела →200 ok. | `groupWrite` |
| `POST /api/v1/teacher/invitations` | Teacher; group_id?,email?,expires_at →201 id,token,expires_at. | `invitations` |
| `DELETE /api/v1/teacher/invitations/{id}` | Teacher/своё pending; без тела →200 ok. | `invitations` |
| `POST /api/v1/invitations/accept` | Student; token →200 ok; повтор accepted409. | `invitations` |
| `POST /api/v1/teacher/students/credentials` | Teacher; name,username?,grade?,phone?,telegram?,program?,note? →201 id,username,password. | `studentCredentials` |

## Банк и материалы


[[Backend 05 — Банк и материалы|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/teacher/tasks` | Teacher; view/общие и каталожные фильтры →200 массив либо TaskCatalogPage. | `teacherTasks` |
| `POST /api/v1/teacher/tasks/pick` | Teacher; TaskPickRequest →200 `{groups:[...]}` с missing. | `pickTeacherTasks` |
| `GET /api/v1/attempts/{id}/items/{item_id}/materials/{artifact_id}` | Участник, Bearer/cookie; материал закреплённой позиции →bytes. | `conditionMaterial` |
| `GET /api/v1/teacher/task-versions/{id}/materials/{artifact_id}` | Teacher, Bearer/cookie; локальный done материал версии →bytes. | `conditionMaterial` |

## Варианты и конструктор


[[Backend 06 — Варианты и конструктор|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/teacher/worksheets` | Teacher; before_id?,limit?,status?,subject?,q? →200 WorksheetListResponse. | `worksheets` |
| `POST /api/v1/teacher/worksheets` | Teacher; CreateWorksheetRequest →201 WorksheetDTO. | `worksheets` |
| `GET /api/v1/teacher/worksheets/{id}` | Teacher/владелец →200 WorksheetDetailDTO. | `worksheets` |
| `PUT /api/v1/teacher/worksheets/{id}` | Teacher/свой draft; UpdateWorksheetRequest →200 ok. | `worksheets` |
| `POST /api/v1/teacher/worksheets/{id}/items` | Teacher/свой draft; AddWorksheetItemRequest →201 WorksheetItemDTO. | `worksheetItems` |
| `PUT /api/v1/teacher/worksheets/{id}/items/order` | Teacher/свой draft; item_ids →200 ok. | `worksheetItems` |
| `PUT /api/v1/teacher/worksheets/{id}/items/{item_id}` | Teacher/свой draft; max_score,settings →200 ok. | `worksheetItems` |
| `DELETE /api/v1/teacher/worksheets/{id}/items/{item_id}` | Teacher/свой draft; без тела →200 ok. | `worksheetItems` |
| `POST /api/v1/teacher/worksheets/draft` | Teacher; SaveDraftInput с expected_revision0 →201 WorksheetDTO. | `worksheetDraft` |
| `GET /api/v1/teacher/worksheets/{id}/draft` | Teacher/свой draft →200 WorksheetDTO + tasks[]. | `worksheetDraft` |
| `PUT /api/v1/teacher/worksheets/{id}/draft` | Teacher/свой draft; SaveDraftInput с актуальной revision →200 WorksheetDTO. | `worksheetDraft` |
| `POST /api/v1/teacher/worksheets/{id}/{action}` | Teacher/владелец; publish/archive без тела, clone с title. Развёртка ниже. | `worksheetAction` |

## Домашняя работа и проверка


[[Backend 07 — Домашняя работа и проверка|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/teacher/assignments` | Teacher; before_id?,limit? →200 AssignmentDTO[]. | `assignments` |
| `GET /api/v1/student/assignments` | Student; before_id?,limit?,tab? →200 AssignmentDTO[]. | `assignments` |
| `POST /api/v1/teacher/assignments` | Teacher; AssignWorksheetRequest →201 AssignmentDTO. | `assignments` |
| `POST /api/v1/teacher/assignments/group` | Teacher; AssignWorksheetToGroupRequest →201 AssignmentDTO[] снимка группы. | `assignments` |
| `GET /api/v1/assignments/{id}` | Участник →200 AssignmentDTO с title,subject,student_name, последней attempt_id/attempt_status, progress, can_remind (у ученика false). | `assignmentAction` |
| `GET /api/v1/assignments/{id}/attempts` | Участник →200 AttemptDTO[] по attempt_no↑. | `assignmentAction` |
| `POST /api/v1/assignments/{id}/{action}` | start:Student; reopen:Teacher; без тела →200 AttemptDTO. | `assignmentAction` |
| `PUT /api/v1/assignments/{id}/{action}` | Teacher; status с status, deadline с due_at →200 ok. | `assignmentAction` |
| `GET /api/v1/attempts/{id}` | Участник →200 AttemptDTO. | `attempts` |
| `GET /api/v1/attempts/{id}/{action}` | answers:Student/Teacher; view=review? →200 разные безопасные проекции, не solve. | `attempts` |
| `POST /api/v1/attempts/{id}/{action}` | submit:Student →200 AttemptDTO; publish:Teacher →200 ok. | `attempts` |
| `PUT /api/v1/attempts/{id}/answers/{item_id}` | Student/свой draft; SaveAnswerRequest →200 SavedAnswer. | `answerWrite` |
| `DELETE /api/v1/attempts/{id}/answers/{item_id}` | Student/свой draft; expected_revision →200 SavedAnswer, полная очистка. | `answerWrite` |
| `POST /api/v1/attempts/{id}/answers/{item_id}/{action}` | Teacher; review/auto-grade с revision и полями оценки →200 ok. | `answerWrite` |
| `POST /api/v1/attempts/{id}/answers/{item_id}/photos` | Student/свой draft; query expected_revision, raw bytes →201 filename,answer_revision. | `photos` |
| `GET /api/v1/attempts/{id}/answers/{item_id}/photos/{filename}` | Участник; прикреплённое имя →200 bytes JPEG/PNG. | `photos` |

## Доска и синхронизация


[[Backend 08 — Доска и синхронизация|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/attempts/{id}/solve` | Участник, Bearer/cookie →200 solvePage; может создать доски. | `solve` |
| `GET /ws/boards/{id}` | Участник, Bearer/cookie + Origin →101 WebSocket, затем кадры протокола. | `upgrade` |
| `GET /api/v1/boards/{id}/files/{file}` | Участник, Bearer/cookie →200 PNG/JPEG bytes. | `getFile` |
| `PUT /api/v1/boards/{id}/files/{file}` | Участник editable, Bearer/cookie + Origin; raw PNG/JPEG →204. | `putFile` |

## Статистика календарь workspace


[[Backend 09 — Статистика календарь workspace|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/teacher/workspace/items` | Teacher; before_id?,limit? →200 WorkspaceItem[] без content. | `workspaceItems` |
| `GET /api/v1/teacher/workspace/items/{id}` | Teacher/владелец →200 WorkspaceItem с content/file. | `workspaceItems` |
| `POST /api/v1/teacher/workspace/items` | Teacher; WorkspaceInput без revision →201 WorkspaceItem. | `workspaceItems` |
| `PUT /api/v1/teacher/workspace/items/{id}` | Teacher/владелец; WorkspaceInput с expected_revision →200 WorkspaceItem. | `workspaceItems` |
| `GET /api/v1/teacher/lessons` | Teacher; from,to МСК [from,to) →200 Lesson[]. | `lessons` |
| `GET /api/v1/student/lessons` | Student; from,to МСК [from,to) →200 Lesson[] без состава. | `lessons` |
| `GET /api/v1/teacher/lessons/{id}` | Teacher/владелец →200 Lesson. | `lessons` |
| `POST /api/v1/teacher/lessons` | Teacher; LessonInput без revision →201 Lesson. | `lessons` |
| `PUT /api/v1/teacher/lessons/{id}` | Teacher/владелец; LessonInput с expected_revision →200 Lesson. | `lessons` |
| `GET /api/v1/teacher/homework` | Teacher; tab (включая lesson),student_id?,before_id?,limit? либо exact distribution_id →200 HomeworkPage; exact не сочетается с фильтрами/пагинацией. | `teacherHomework` |
| `GET /api/v1/teacher/overview` | Teacher →200 pending + activity[7]. | `teacherOverview` |
| `GET /api/v1/results/summary` | Teacher/student; from?,to?,student_id?,limit?,cursor? →200 ResultSummary. | `resultSummary` |
| `POST /api/v1/teacher/workspace/items/upload` | Teacher; multipart title,file →201 WorkspaceItem. | `workspaceUpload` |
| `GET /api/v1/teacher/workspace/items/{id}/download` | Teacher/владелец →200 bytes attachment, Range обрабатывает ServeContent. | `workspaceDownload` |

## Telegram и почта


[[Backend 11 — Telegram и почта|Разбор правил и ошибок]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `POST /api/v1/auth/telegram` | Устаревший внешний маршрут. Возвращает 404 для входа через Telegram. | `accountAPI.register` |
| `POST /api/v1/me/telegram` | Bearer. Выдаёт одноразовую ссылку подключения к боту для уведомлений. | `telegramAccount` |
| `DELETE /api/v1/me/telegram` | Bearer, без тела →200 AccountSettings + новый token. | `telegramAccount` |
| `POST /api/v1/auth/password/reset/request` | Публичный; email →202 `{ok:true}`, при отсутствии/занятости отправки 503. | `requestReset` |
| `POST /api/v1/auth/password/reset/confirm` | Публичный; token,password →200 `{ok:true}`, без сессии. | `confirmReset` |
| `POST /api/v1/assignments/{id}/remind` | Teacher, собственное назначение. Необязательный UUID `operation_id` позволяет получить результат повторной операции. Успех →200 `{sent:true}`. | `remind` |

## Дополнения к разделу «Аккаунт и безопасность»

[[Backend 03 — Аккаунт и безопасность|Разбор модуля]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/me/telegram/config` | Bearer. Возвращает состояние настройки бота для текущего аккаунта. | `telegramConfig` |
| `POST /api/v1/admin/login` | Логин и пароль администратора. Успех возвращает отдельный административный токен. | `registerAdmin` |
| `POST /api/v1/admin/logout` | Административный Bearer. Завершает текущий административный сеанс. | `registerAdmin` |
| `GET /api/v1/admin/overview` | Административный Bearer. Возвращает счётчики пользователей, журнал запусков и текущие счётчики банка `bank.total`, `bank.by_source`. | `registerAdmin` |
| `GET /api/v1/admin/users` | Административный Bearer. Возвращает страницу аккаунтов с фильтрами и курсором. | `registerAdmin` |
| `GET /api/v1/admin/users/{id}` | Административный Bearer. Возвращает карточку указанной учётной записи. | `registerAdmin` |
| `POST /api/v1/admin/users/{id}/actions` | Административный Bearer. Заморозка, восстановление или удаление с подтверждением ID. | `registerAdmin` |
| `POST /api/v1/admin/users/{id}/password` | Административный Bearer, JSON `{password}`. Меняет пароль и отзывает сессии цели и токены восстановления. | `registerAdmin` |
| `GET /api/v1/admin/imports` | Административный Bearer. Возвращает журнал запусков с фильтрами и фактические счётчики банка, независимые от фильтров. | `registerAdmin` |


## Дополнения к разделу «Доска и синхронизация»

[[Backend 08 — Доска и синхронизация|Разбор модуля]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/boards/{id}/presentation` | Участник доски. Получает имя файла, слайды, общий выбор и права. | `getPresentation` |
| `POST /api/v1/boards/{id}/presentation` | Преподаватель с правом записи. Байты PPTX и `X-Presentation-Filename`. При успехе сохраняет презентацию и сцены слайдов. | `attachPresentation` |
| `PUT /api/v1/boards/{id}/presentation` | Участник с правом записи, JSON `{selected_slide}`. Меняет общий выбор слайда. | `selectPresentationSlide` |
| `GET /api/v1/boards/{id}/presentation/original` | Участник с доступом к доске. Скачивает исходные байты PPTX. | `presentationOriginal` |


## Дополнения к разделу «Статистика календарь workspace»

[[Backend 09 — Статистика календарь workspace|Разбор модуля]]

| Зарегистрированный метод и путь | Вход → выход | Обработчик |
| --- | --- | --- |
| `GET /api/v1/teacher/crm/summary` | Teacher. Сводка и агрегаты за период. | `crmHandler.summary` |
| `PUT /api/v1/teacher/crm/settings` | Teacher. Сохраняет цели и бюджет кабинета. | `crmHandler.settings` |
| `GET /api/v1/teacher/crm/students` | Teacher. Страница карточек владельца с балансами. | `crmHandler.students` |
| `POST /api/v1/teacher/crm/students` | Teacher. Создаёт карточку CRM. | `crmHandler.createStudent` |
| `GET /api/v1/teacher/crm/students/{id}` | Teacher. Открывает карточку ученика. | `crmHandler.student` |
| `PUT /api/v1/teacher/crm/students/{id}` | Teacher. Меняет карточку с проверкой ревизии. | `crmHandler.updateStudent` |
| `GET /api/v1/teacher/crm/entries` | Teacher. Страница финансовых записей периода по фильтрам. | `crmHandler.entries` |
| `POST /api/v1/teacher/crm/entries` | Teacher. Добавляет занятие, оплату или расход. | `crmHandler.createEntry` |
| `GET /api/v1/teacher/crm/entries/{id}` | Teacher. Возвращает финансовую запись. | `crmHandler.entry` |
| `PUT /api/v1/teacher/crm/entries/{id}` | Teacher. Меняет финансовую запись с проверкой ревизии. | `crmHandler.updateEntry` |
| `DELETE /api/v1/teacher/crm/entries/{id}` | Teacher. Отменяет запись и исключает её из расчётов. | `crmHandler.voidEntry` |
| `GET /api/v1/teacher/google-calendar` | Teacher. Состояние подключения, уроки и доступные окна. | `googleCalendar.handle` |
| `POST /api/v1/teacher/google-calendar/connect` | Teacher. Создаёт состояние OAuth и выдаёт адрес авторизации. | `googleCalendar.handle` |
| `POST /api/v1/teacher/google-calendar/callback` | Teacher. Проверяет OAuth и сохраняет подключение. | `googleCalendar.handle` |
| `POST /api/v1/teacher/google-calendar/disconnect` | Teacher. Снимает локальную привязку. | `googleCalendar.handle` |
| `POST /api/v1/teacher/google-calendar/lessons/{id}/sync` | Teacher. Экспортирует актуальную версию собственного урока. | `googleCalendar.handle` |
| `GET /api/v1/teacher/journal` | Teacher. Возвращает список своих учеников для журнала. | `serveJournal` |
| `GET /api/v1/teacher/journal/{student}` | Teacher. Возвращает журнал связанного ученика. | `serveJournal` |
| `PUT /api/v1/teacher/journal/{student}` | Teacher. Меняет профиль журнала. | `serveJournal` |
| `PUT /api/v1/teacher/journal/{student}/lessons/{lesson}` | Teacher. Сохраняет данные и отметки урока. | `serveJournal` |
| `PATCH /api/v1/teacher/journal/{student}/lessons` | Teacher. Обновляет набор строк своего журнала. | `serveJournal` |
| `GET /api/v1/teacher/journal/{student}/cover` | Teacher. Читает изображение обложки по правам связи. | `serveJournal` |
| `POST /api/v1/teacher/journal/{student}/cover` | Teacher. Сохраняет новую обложку журнала. | `serveJournal` |
| `DELETE /api/v1/teacher/journal/{student}/cover` | Teacher. Сбрасывает пользовательскую обложку. | `serveJournal` |
| `POST /api/v1/teacher/journal/{student}/lessons/{lesson}/materials` | Teacher. Загружает материал связанного урока. | `serveJournal` |
| `PUT /api/v1/teacher/journal/{student}/lessons/{lesson}/materials/{material}` | Teacher. Меняет видимость материала урока. | `serveJournal` |
| `GET /api/v1/student/journal` | Student. Возвращает журнал и доступные материалы текущего ученика. | `serveJournal` |
| `GET /api/v1/journal/materials/{material}` | Участник с правом чтения. Получает байты материала. | `serveJournal` |
| `GET /api/v1/teacher/lessons/{id}/room` | Teacher. Читает комнату собственного занятия. | `lessonRoom` |
| `GET /api/v1/student/lessons/{id}/room` | Student. Читает комнату своего занятия. | `lessonRoom` |
| `POST /api/v1/teacher/lessons/{id}/room/start` | Teacher. Запускает комнату собственного занятия. | `lessonRoom` |
| `POST /api/v1/teacher/lessons/{id}/room/activities` | Teacher. Добавляет вариант или отдельное задание в урок. | `lessonRoom` |

## Допустимые значения action


| Реальный запрос | Вход | Успех / важный отказ |
| --- | --- | --- |
| POST worksheets/id/publish |Без тела. |200 WorksheetDTO; пустой draft400, чужой 404, архив 409. |
| POST worksheets/id/archive |Без тела. |200 ok; повтор безопасен. |
| POST worksheets/id/clone |`{title}`. |201 новый draft. |
| POST assignments/id/start |Без тела, Student. |200 текущий/новый draft; закрыто/лимит 409. |
| POST assignments/id/reopen |Без тела, Teacher. |200 draft; в том же лимите. |
| PUT assignments/id/status |`{status:"active/closed/cancelled"}` — одно enum-значение, не строка со слэшами. |200 ok. |
| PUT assignments/id/deadline |`{due_at:RFC3339 либо null}`. |200 ok. |
| GET attempts/id/answers |Необязательный `view=review`. |200 ученическая либо учительская проекция. |
| POST attempts/id/submit |Без тела, Student. |200 AttemptDTO; ответы берутся из БД. |
| POST attempts/id/publish |Без тела, Teacher. |200 ok; непроверенные ответы 409. |
| POST attempts/id/answers/item/review |`{revision,score,comment}`. |200 ok; только submitted. |
| POST attempts/id/answers/item/auto-grade |`{revision}`. |200 ok; не reviewed, короткий поддерживаемый эталон. |

Пути таблицы выше для краткости показаны без `/api/v1/`. Слэш в статусной подсказке перечисляет варианты, а не новое значение enum.

`POST assignments/id/status`, `PUT assignments/id/start` и прочие неверные сочетания методов не становятся поддержанными из-за регистрации `{action}`: обработчик возвращает 404. Неизвестный action —404, иногда после проверки роли. Конкретные `/remind`, `/solve`, `/photos` и `/draft` имеют более точные регистрации и выбираются ServeMux раньше общего шаблона.

## Действия без собственного маршрута


Экспорт PNG/SVG доски выполняет браузер. Работу над ошибками собирает Django через существующие чтения + draft. Отдельного HTTP для DisableUser, Link/UnlinkTeacherStudent, MarkExternal и управления очередью артефактов нет. Маршруты удаления урока и объекта рабочей области отсутствуют.
