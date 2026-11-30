# GO EdTech — API для подключения готового фронта

Django уже вызывает перечисленные API. Нужно заменить временные обработчики из `backend/cmd/server/frontend_api_stubs.go` рабочими реализациями Go, сохранив совместимость с фронтом. Передача единая. Подключайте обработчики в `backend/cmd/server/main.go` взамен регистрации соответствующих заглушек.

## Граница работы

- **Оставляем действующими** календарь (текущие маршруты занятий и проверка ревизии), доску (сессия, синхронизация, материалы), обычный вход, приглашения, права доступа, выдачу и выполнение ДЗ, проверку и публикацию. В существующих ручках сохраняем фильтры вариантов, поиск и подбор задач, оформление групп, фильтр ДЗ ученика и режим просмотра условия при проверке. БД и миграции сохраняем.
- **Передаём на реализацию** сводку преподавателя, статистику, список ДЗ и очереди проверки, напоминания, карточки ученика и ресурсы групп, рабочую область и расширенные настройки аккаунта. Telegram и восстановление пароля входят в тот же контракт и могут быть отключены конфигурацией.
- **Текущее состояние ветки.** Заглушки чтения возвращают пустые данные в ожидаемом формате. Заглушки записи и отправки возвращают `503` с JSON-ошибкой. Скачивание из рабочей области возвращает `404`, виджет Telegram отключён. Заглушки помечаются заголовком `X-EdTech-Placeholder: 1`. Приватные запросы по-прежнему требуют сессию и проверяют роль.
- **Временное поведение списка ДЗ.** Заглушка `GET /teacher/homework` возвращает `{total:0,next_before_id:null,rows:[],placeholder:true}`. По этому признаку Django берёт реальные назначения из `GET /teacher/assignments`, показывает базовый список и фильтрует только текущую страницу. Рабочий обработчик `/teacher/homework` возвращает полноценное группирование и курсор без поля `placeholder`. После подключения удаляем временный обход.

Ниже пути указаны без общего префикса `/api/v1`. Приватные запросы передают `Authorization: Bearer <token>`. Обычный формат — JSON, ID — целые, даты — `YYYY-MM-DD`, время — RFC3339 с часовым поясом, пустые списки — `[]`. Ошибки: `{"error":"Сообщение"}` и соответствующий статус `400/401/403/404/409/429/503`. Проверяем доступ к конкретному объекту на сервере.

## Сводка, результаты и домашние работы

| Запрос | Вход | Ответ |
|---|---|---|
| `GET /teacher/overview` | Сессия преподавателя | `200` и `{"pending":0,"activity":[{"day":"2026-11-30","count":0}]}`. `pending` — работы на ручной проверке, `activity` — сдачи по дням МСК. |
| `GET /results/summary` | Необязательные `from,to,student_id,limit,cursor`. Ученик читает только свои результаты, фильтр ученика для преподавателя. | `200` и объект статистики ниже. |
| `GET /teacher/homework` | `tab` со значениями `deliveries`, `active`, `completed`, `review`, `reviewed`. По умолчанию `deliveries`. Также `student_id,before_id,limit`. | `200` и `{total,next_before_id,rows}`. Курсор — целое или `null`, `rows` — массив строк назначения. |
| `POST /assignments/{id}/remind` | Пустое тело. Назначение принадлежит преподавателю, активно, срок не истёк, ученик привязал Telegram и включил напоминания. | `200` и `{"sent":true}` после отправки, `409` при недоступности, `429` при повторе, `503` при сбое доставки. |

```json
{"summary":{"count":0,"score":"0","maximum":"0","percent":null},
 "by_student":[],"by_task_number":[],"history":[],"recent":[],
 "next_cursor":"","daily":[],"weekly":[],"correct":0,"timed":0,"on_time":0}
```

В статистике `by_student` содержит метрики из `summary` плюс `student_id,student_name`, а `by_task_number` — метрики плюс `subject,exam_type,task_number`. История `history/recent` содержит `id,student_id,student_name,title,attempt_no,submitted_at,score,maximum,percent`. `id` — ID попытки, баллы — десятичные строки, процент — целое или `null`. Только опубликованные результаты. `daily` — `{day,subject,percent}`, `weekly` — `{week,on_time,late}`. Без следующей страницы `next_cursor=""`.

```json
{"id":31,"worksheet_id":10,"student_id":7,"worksheet_title":"Графики",
 "subject":"math","distribution_id":"a3a37a92-38c4-493d-9af4-aa850a4c2742",
 "due_at":null,"status":"active","attempt_status":"draft","attempt_id":57,
 "can_remind":false,"progress":{"saved":2,"total":6}}
```

В ДЗ `progress` может быть `null`, без попытки можно опустить `attempt_status,attempt_id`, после сдачи добавить `submitted_at`. В `deliveries` сначала выбираются и пагинируются выдачи по `distribution_id`, затем в плоский `rows` попадают все доступные получатели выбранных выдач. `total` — число выдач. В остальных вкладках пагинация по назначениям. `active` — действующие несданные работы, `completed` — закрытые, просроченные или сданные, `review/reviewed` — очереди по последней попытке.

## Ученики, группы и рабочая область

| Запрос | Запрос и ответ |
|---|---|
| `GET/PUT /teacher/students/{id}/settings` | GET возвращает `{phone,telegram,program,note,avatar_color}`, все поля строки. PUT принимает подмножество полей и возвращает полный объект. Пропущенные поля сохраняются. |
| `POST /teacher/students/credentials` | `{name,username?,grade?,phone?,telegram?,program?,note?}` → `201 {id,username,password}`. Сервер создаёт связанного ученика, генерирует пароль и показывает его один раз, хранит хеш. |
| `GET /teacher/students/{id}/boards`, `GET /teacher/groups/{id}/boards` | `200` и массив `{id,attempt_id,title,position,updated_at,preview}`. `position` — число или `null`, `preview` — массив элементов `{type,x,y,width,height,text?,angle?,points?}` или `[]`. В рабочем ответе ID открывают доступную преподавателю доску. |
| `GET /teacher/groups/{id}/work` | `200 {total,rows}`, строки в том же формате, что в списке ДЗ. |

База рабочей области — `/teacher/workspace/items`. `GET` списка принимает `before_id,limit` и возвращает **массив**, `GET /{id}` — один объект. `POST` создаёт с `201`, `PUT /{id}` обновляет с `200`. Тело `{kind,title,content,expected_revision?}`, при конфликте ревизии — `409`.

- Объект `{id,kind,title,revision,created_at,updated_at,content?,file?}`. Для `note/document` содержимое `{text:string}`, для `table` — `{rows:string[][]}`, для `file` хранятся метаданные `{name,mime,size}`. PUT файла меняет название.
- `POST /upload` — multipart с полями `title,file`. PDF, PNG, JPEG до 5 МиБ. Ответ `201` с объектом, `413` при превышении размера, `415` при неверном типе. `GET /{id}/download` — байты с `Content-Type` и `Content-Disposition` с именем, только для владельца.

## Аккаунт, Telegram и почта

- `GET/PATCH /me/account` → `{username,telegram_linked,telegram_username,telegram_reminders}`. PATCH принимает `username` и/или `telegram_reminders`. `POST /me/password`: `{current_password,new_password}` → `{token}` новой сессии.
- `GET /auth/telegram/config` → `{enabled,bot_username}`. Для отключённой интеграции `{"enabled":false,"bot_username":""}`. `POST /auth/telegram` и `POST /me/telegram` принимают подписанную нагрузку `{id,first_name,auth_date,hash,last_name?,username?,photo_url?}`. Вход возвращает `{token}` для уже привязанного аккаунта, привязка — объект настроек, `DELETE /me/telegram` — настройки плюс новый `token`. Проверять подпись, свежесть, уникальность привязки и повторы.
- `POST /auth/password/reset/request`: `{email}` → `202 {"ok":true}` без раскрытия существования аккаунта. Если доставка не настроена — `503`. `POST /auth/password/reset/confirm`: `{token,password}` → `200 {"ok":true}` после применения действительного одноразового токена.

## Дополнения и приёмка

- В `GET /teacher/worksheets` добавить в элемент `difficulty: "base" | "advanced" | "high" | null`. Брать среднюю сложность закреплённых заданий с известным уровнем и округлять до ближайшего уровня. Если уровень ни у одного задания не известен — `null`.
- В `GET /teacher/tasks` добавить в карточку связанной задачи `related_block: {common_text,tasks:[{id,task_number}]}` для конкретного набора ЕГЭ по информатике 19–21 и ОГЭ по математике 1–5. `id` — ID задачи каталога. Связь определяется происхождением набора. Для общих вложений предлагается `related_block.materials: [{name,url,inline}]` в формате материалов условия. Стабильный идентификатор набора `block_id` полезен для будущей автозамены, а повторяемость выбора должна держаться на закреплённых версиях. Фронт уже умеет показывать общее текстовое условие и открывать указанные карточки. Поддержка вложений общего блока и совместимой автозамены требует отдельных изменений интерфейса.
- Приёмка одним проходом: убедиться, что реальный API убрал заголовок заглушки и `placeholder`, запись видна после повторного GET. Затем преподаватель выдаёт работу, ученик сдаёт, преподаватель публикует, ученик видит результат. Дополнительно проверить пагинацию, пустые списки, открытие реальной доски из карточки, чужие ID, конфликт ревизии и состояние отключённых интеграций. Потребители API находятся в `frontend/overview_ui.py`, `statistics_ui.py`, `learning_ui.py`, `people_ui.py`, `workspace_ui.py`, `account_ui.py`.
