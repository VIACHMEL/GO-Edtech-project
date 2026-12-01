---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-01
---

# Исходники и функции


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

Индекс сформирован по Go AST текущего рабочего дерева. Каждый именованный метод/функция перечислен один раз с назначением и строкой начала. Это **не оценка тестового покрытия**. Номера строк соответствуют snapshot-хешам в `source-manifest.json`; после изменения кода индекс требуется сверить заново.
Параметры и JSON-поля всех 131 типа: [[Backend 15 — Структуры данных]]. Глубокое объяснение алгоритма указано у каждого файла. Одинаковые `Service`-обёртки намеренно объяснены короче: они передают аргументы и преобразуют ответ, не дублируют правила SQL.

## cmd/import-shkolkovo/main.go

[Открыть исходник](../../../backend/cmd/import-shkolkovo/main.go) · Разбор: [[Backend 10 — Импорт заданий]]. SHA-256 `a58751d02e93a42b9f90bfb7a7b8489ec4b64f3ba8b6b456be1c8e37fe8f6ccc`.
Типы: `record`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `run` · строка 28 | Читает/валидирует весь JSON; dry-run либо транзакционная запись AddTasks с --write. |
| `main` · строка 81 | Запускает CLI, печатает ошибку и ненулевой exit code. |

## cmd/kompege/assets.go

[Открыть исходник](../../../backend/cmd/kompege/assets.go) · Разбор: [[Backend 10 — Импорт заданий]]. SHA-256 `b4960237752a15fd98c8913b1b57b6de3df3dffb64346ed23be7bb623a19fd59`.
Типы: `taskMaterial`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `allowedMaterialURL` · строка 31 | Разрешает только https://kompege.ru без пользователя/нестандартного host. |
| `materialData` · строка 35 | Читает валидную data URI либо ограниченный файл с проверкой redirect/размера. |
| `materialFormat` · строка 73 | Проверяет MIME/расширение/сигнатуру вложения, выделяет SVG отдельным типом. |
| `saveTaskMaterials` · строка 121 | Перечисляет images/subtasks/files, скачивает, хеширует и пишет в DATA_ROOT. |
| `writeMaterial` · строка 171 | Переиспользует те же bytes либо атомарно Rename временного файла. |
| `storeTaskMaterials` · строка 200 | Последовательно регистрирует pending/done каждого уже сохранённого материала. |

## cmd/kompege/content.go

[Открыть исходник](../../../backend/cmd/kompege/content.go) · Разбор: [[Backend 10 — Импорт заданий]]. SHA-256 `c85a35a2ca9a1a9cd649412e253b160ff8ad38e67b9c4811fda71379cd218268`.
Типы: `TableCell`, `TableData`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `prepareFiles` · строка 28 | Разбирает строковые/объектные ссылки files, нормализует URL/имя. |
| `cleanHTML` · строка 69 | Применяет существующую bluemonday UGC policy. |
| `validateInlineImage` · строка 71 | Проверяет допустимый data MIME, Base64 и лимит 1 МиБ. |
| `prepareHTML` · строка 97 | Проверяет картинки до санации, нормализует ссылки, контролирует сохранность inline. |
| `htmlToText` · строка 180 | Делает plain-text fallback с таблицами/pre/переводами и метками картинок. |
| `prepareSubtasks` · строка 229 | Собирает очищенные HTML/ответы/уровни/таблицы/картинки подзаданий в metadata. |
| `nodeText` · строка 261 | Рекурсивно собирает текст ячейки, сохраняя br. |
| `cellSpan` · строка 279 | Читает положительный colspan/rowspan, иначе 1. |
| `extractTables` · строка 291 | Извлекает строки/ячейки/header/span; вложенная таблица не смешивается с родительскими строками. |

## cmd/kompege/convert.go

[Открыть исходник](../../../backend/cmd/kompege/convert.go) · Разбор: [[Backend 10 — Импорт заданий]]. SHA-256 `794cffce45c161b5896cee59a6057abc04bb9eb714f1aa3a5f30dcad64281bb4`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `sourceYear` · строка 15 | Извлекает год только из фразы «демоверсия 20xx». |
| `prepareExamTask` · строка 27 | Выделяет 20/21 с общим контекстом 19 и отдельным URL; проверяет качество. |
| `prepareDBTask` · строка 74 | Преобразует источник КЕГЭ в Task/plain-text/metadata, short_answer и exam_part. |

## cmd/kompege/import.go

[Открыть исходник](../../../backend/cmd/kompege/import.go) · Разбор: [[Backend 10 — Импорт заданий]]. SHA-256 `cba8c7ac401543d2e76950f511c288a643121c99bd5237f088ad35325d55dc0b`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `fetchWithRetry` · строка 17 | 404 пропускает, 403/429 останавливает; временные ошибки повторяет до 3 раз. |
| `saveProgress` · строка 50 | Атомарно сохраняет следующий ID через соседний tmp/Rename. |
| `loadProblemIDs` · строка 58 | Читает журнал проблемных числовых ID, отсутствие файла→пустой набор. |
| `saveProblemID` · строка 81 | Append+Sync одного проблемного ID в журнал. |
| `isImageOnly` · строка 93 | Определяет fallback без текста, состоящий из меток изображений/разделителей. |
| `taskQualityProblem` · строка 98 | Находит hidden/пустые условия/ответы/подзадачи/условие только картинкой. |
| `selectBank` · строка 125 | Отбирает по 10 каждого номера, дедуплицирует текст+материалы, печатает фактический дефицит. |
| `importTask` · строка 265 | Скачивает все материалы, записывает версию, затем отдельно регистрирует артефакты. |
| `importRange` · строка 282 | Продолжает диапазон по progress, журналирует проблемы, останавливается на критической ошибке. |

## cmd/kompege/main.go

[Открыть исходник](../../../backend/cmd/kompege/main.go) · Разбор: [[Backend 10 — Импорт заданий]]. SHA-256 `c9254b03ab92d677bb47e22bb29db28f75f8aedf27088abbb1e53b6148ecc67e`.
Типы: `KompegeTask`, `SubTask`, `taskHTTPError`, `taskDecodeError`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*taskHTTPError.Error` · строка 42 | Формирует текст ошибки HTTP-статуса либо повреждённого JSON источника. |
| `*taskDecodeError.Error` · строка 46 | Формирует текст ошибки HTTP-статуса либо повреждённого JSON источника. |
| `*taskDecodeError.Unwrap` · строка 49 | Сохраняет исходную decode-ошибку для errors.As/Is. |
| `difficultyName` · строка 51 | Уровни 0/1/2→base/advanced/high, иначе unknown. |
| `getTask` · строка 64 | Обёртка source JSON task/ID с сохранением исходного ID. |
| `getSourceJSON` · строка 71 | GET API КЕГЭ, HTTP200, тело≤16 МиБ и строгая декодируемость JSON. |
| `main` · строка 97 | Запускает CLI; печатает ошибку в stderr и завершает с кодом 1 при неуспехе. |
| `run` · строка 104 | Разбирает режим отбора/ID/диапазона, создаёт HTTP-клиент и при записи БД. |

## cmd/server/account_api.go

[Открыть исходник](../../../backend/cmd/server/account_api.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]]. SHA-256 `c0ac299a7093cdfadf29178b3f808328541c1a5ceadfba07aa922d2d85e3a8ae`.
Типы: `accountAPI`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*accountAPI.register` · строка 28 | Регистрирует 10 маршрутов личных настроек, Telegram, восстановления и напоминания. |
| `*accountAPI.settings` · строка 41 | GET/PATCH личного логина и согласия с проверкой Telegram. |
| `*accountAPI.password` · строка 73 | Проверяет прежний пароль, меняет хеш и вращает сессию. |
| `*accountAPI.telegramConfig` · строка 108 | Возвращает только enabled и публичное имя бота. |
| `*accountAPI.telegramAccount` · строка 116 | Проверяет proof и выполняет вход/привязку; отвязка отзывает сессии. |
| `*accountAPI.requestReset` · строка 175 | 202 и до 4 фоновых писем: резервирует запрос, отправляет SMTP и только после успеха активирует ссылку. Сбой сохраняет прежнюю. |
| `*accountAPI.confirmReset` · строка 224 | Проверяет формат/действительность токена, атомарно меняет пароль и отзывает доступ. |
| `*accountAPI.remind` · строка 260 | Проверяет назначение/согласие, минутный лимит, вызывает sendMessage. |

## cmd/server/accounts.go

[Открыть исходник](../../../backend/cmd/server/accounts.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]]. SHA-256 `87a334ec2d72cbdd92dbd49406917769fad41679914362d67e639103c800298b`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `register` · строка 15 | Регистрирует пользователя с хешем; возвращает публичный профиль без сессии. |
| `updateProfile` · строка 40 | Различает пропуск grade и null; обновляет безопасные поля. |
| `invitations` · строка 71 | Создаёт/отзывает приглашение либо принимает его за текущего ученика. |

## cmd/server/auth.go

[Открыть исходник](../../../backend/cmd/server/auth.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]]. SHA-256 `f597ecf3ba9b5924a0351572ab740227ebdd258a7605170d2e37f2060ca10c93`.
Типы: `session`, `sessions`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `hashPassword` · строка 37 | Проверяет 8…128 байт; создаёт PBKDF2 с новой солью. |
| `checkPassword` · строка 52 | Проверяет формат хеша и constant-time совпадение вычисленного ключа. |
| `login` · строка 69 | Выбирает login/email, проверяет пароль/активность, выдаёт сессию. |
| `newToken` · строка 108 | Генерирует 32 случайных байта и возвращает 64hex. |
| `*sessions.issue` · строка 116 | Удаляет устаревшие сессии и сохраняет новый token на 24 часа. |
| `sendSession` · строка 133 | Выдаёт token и записывает его JSON-ответом. |
| `currentUser` · строка 142 | Проверяет Bearer, срок, активность пользователя и auth_version. |
| `boardActor` · строка 170 | Для маршрутов доски переводит cookie в ту же проверку Bearer. |
| `logout` · строка 188 | Удаляет сессию по токену; повтор безопасен. |
| `sendJSON` · строка 196 | Ставит JSON/no-store/статус и кодирует тело ответа. |
| `sendError` · строка 203 | Сопоставляет ошибки БД HTTP-статусам; неизвестные логирует. |
| `readJSON` · строка 219 | Ограничивает тело 2 МиБ, запрещает неизвестные поля и второй JSON. |

## cmd/server/drafts.go

[Открыть исходник](../../../backend/cmd/server/drafts.go) · Разбор: [[Backend 06 — Варианты и конструктор]]. SHA-256 `98ec8bea5b9588504bbf87a2caefb7ace4388953f01d6167cc4e773d0070c01a`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `worksheetDraft` · строка 10 | HTTP-вход атомарного сохранения/чтения конструктора. |

## cmd/server/homework.go

[Открыть исходник](../../../backend/cmd/server/homework.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `8e07f9cdbb1d42bd72aedc6a5030d711253090bacb41ca8ae1911ca2291279e1`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `teacherHomework` · строка 11 | Проверяет фильтры страницы ДЗ; уточняет доступность напоминаний. |
| `teacherOverview` · строка 63 | Читает SQL-сводку за 7 московских дней. |

## cmd/server/learning.go

[Открыть исходник](../../../backend/cmd/server/learning.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `11aef21c13c79c6ba7bd36d357dab2b4b7180e8714d6206b545cda95de18679f`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `assignments` · строка 13 | HTTP-выдача ученику/группе и ролевые списки назначений. |
| `assignmentAction` · строка 72 | Читает назначение/попытки; start/reopen/status/deadline с проверкой метода и роли. |
| `attempts` · строка 155 | Метаданные/ответы попытки, review-представление, сдача и публикация. |
| `reviewCondition` · строка 263 | Строит представление условия с защищённым URL данной позиции попытки. |
| `answerWrite` · строка 267 | Сохранение/очистка ученика или ручная/автопроверка учителя. |

## cmd/server/lessons.go

[Открыть исходник](../../../backend/cmd/server/lessons.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `a1b724320ccf8b17989685dadc52aca13705aa1dbd80702daed6ece1f1f9bec2`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `lessonDateRange` · строка 15 | Парсит МСК-даты, проверяет полуоткрытый диапазон до 31 дня. |
| `lessons` · строка 27 | HTTP-списки обеих ролей, чтение и сохранение занятия преподавателя. |

## cmd/server/mail.go

[Открыть исходник](../../../backend/cmd/server/mail.go) · Разбор: [[Backend 11 — Telegram и почта]]. SHA-256 `cd15ccb3f3876e1d411035248f7ffb6151c52f6efdace49d3b0dfcf05958a7ef`.
Типы: `resetMailer`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `loadResetMailer` · строка 27 | Проверяет env SMTP/URL и создаёт клиент либо отключает почту. |
| `*resetMailer.send` · строка 58 | TLS/STARTTLS SMTP-диалог и письмо с одноразовой ссылкой; пароль не отправляет. |

## cmd/server/main.go

[Открыть исходник](../../../backend/cmd/server/main.go) · Разбор: [[Backend 01 — Запуск и HTTP]]. SHA-256 `be1ef01e321e7e59657f2ba31b0aeecc735c74247ef5d12eed3ce97f08abca96`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `main` · строка 20 | Стартовый режим hash-password либо создание БД/сессий/клиентов/маршрутов и HTTP-сервера. |
| `health` · строка 255 | Возвращает status:ok; БД в этом запросе не проверяет. |

## cmd/server/people.go

[Открыть исходник](../../../backend/cmd/server/people.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `0f71b3a33b1355104058e528b76ac4ad54081b4acb3f2da54925ab491b1e9100`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `studentSettings` · строка 10 | Читает/частично обновляет приватные поля собственной связи с учеником. |
| `studentCredentials` · строка 41 | Создаёт случайные учётные данные и атомарно связанного ученика. |
| `teacherResources` · строка 93 | Проверяет свою группу/ученика, отдаёт доски либо выдачи группы. |

## cmd/server/photos.go

[Открыть исходник](../../../backend/cmd/server/photos.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `9c4a5511be28fe4d81fb120586234f782ed8c6243a123cc5f663afbef65c7369`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `photos` · строка 17 | Проверяет позицию, пишет/читает приватное фото через answer_data и ревизию. |

## cmd/server/statistics.go

[Открыть исходник](../../../backend/cmd/server/statistics.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `aca6f7a06caf320e994bb272fe2728df99e821d4c907d6293d96f4aec19e3b8c`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `resultSummary` · строка 14 | Валидирует фильтры/курсор статистики; формирует следующий курсор истории. |

## cmd/server/teacher.go

[Открыть исходник](../../../backend/cmd/server/teacher.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `8b86c34d190a91af11fab9ae817dbd7c87bb3aa583a70ef232c500d5fce8cf5d`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `me` · строка 15 | Возвращает безопасный профиль по действующей сессии. |
| `teacherList` · строка 24 | Направляет запрос списка учеников/групп в teacherdata. |
| `groupWrite` · строка 53 | Проверяет владельца active-группы; создаёт/редактирует/архивирует/меняет состав. |
| `teacherTasks` · строка 152 | Выбирает каталог либо случайный список, валидирует параметры. |
| `publicTasks` · строка 225 | Собирает безопасные карточки с материалами и доказуемыми related_block; не выдаёт answer/solution/внутренние metadata. |
| `pickTeacherTasks` · строка 259 | HTTP-вход подбора, преобразует группы задач в публичный ответ. |
| `optionalTaskID` · строка 299 | Пустое значение→0; иначе положительный int64. |

## cmd/server/telegram.go

[Открыть исходник](../../../backend/cmd/server/telegram.go) · Разбор: [[Backend 11 — Telegram и почта]]. SHA-256 `375bfb8f23d0773611d3232404cfcb07a40229d54deb0dcc9a3f6b4722a153cb`.
Типы: `telegramClient`, `telegramLogin`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `loadTelegram` · строка 33 | Читает env, при необходимости getMe, проверяет username бота. |
| `*telegramClient.call` · строка 64 | Ограниченный POST в Bot API; заменяет внешние ошибки безопасными. |
| `*telegramClient.verify` · строка 112 | Проверяет 5-минутную Telegram HMAC-подпись и возвращает proof для БД. |

## cmd/server/worksheets.go

[Открыть исходник](../../../backend/cmd/server/worksheets.go) · Разбор: [[Backend 06 — Варианты и конструктор]]. SHA-256 `949959f1e5f4bdc1db93aaefab3d7bb0a47e311e19689a9ba61fc565be693268`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `worksheets` · строка 12 | HTTP-CRUD метаданных и списка собственных вариантов. |
| `worksheetAction` · строка 75 | Разрешает publish/archive/clone, остальные действия 404. |
| `worksheetItems` · строка 120 | HTTP-изменения позиций, удаления и полного порядка. |
| `pathID` · строка 176 | Читает положительный path parameter или отвечает 400. |
| `pageParameters` · строка 185 | Разбирает before_id/limit стандартной страницы. |

## cmd/server/workspace.go

[Открыть исходник](../../../backend/cmd/server/workspace.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `5243951a5a7933d96a5f00880ff4e3bf938fddb511042f807f5c39a693600df9`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `workspaceItems` · строка 14 | Teacher-only список/detail/create/update с проверкой ID и JSON. |
| `workspaceUpload` · строка 64 | Ограничивает multipart, передаёт bytes валидатору, различает 413/415. |
| `workspaceDownload` · строка 112 | Проверяет владельца, отдаёт bytes attachment/no-store/nosniff. |

## internal/boardhttp/files.go

[Открыть исходник](../../../backend/internal/boardhttp/files.go) · Разбор: [[Backend 08 — Доска и синхронизация]]. SHA-256 `11933b6da7e316bd99d9fe98a001254179c86f941940d273a9d351d7fd073fd6`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*Handler.getFile` · строка 12 | Возвращает изображение доступной доски с защитными заголовками. |
| `*Handler.putFile` · строка 28 | Проверяет Origin, размер/MIME; сохраняет неизменный файл, успех 204. |

## internal/boardhttp/handler.go

[Открыть исходник](../../../backend/internal/boardhttp/handler.go) · Разбор: [[Backend 08 — Доска и синхронизация]]. SHA-256 `166aebe930bbbce3317ff2b751b0874ed65f5b9d197ded3551491637b81028c1`.
Типы: `Actor`, `Handler`, `boardRef`, `solveTask`, `solvePage`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `Register` · строка 24 | Регистрирует 6 маршрутов решалки, материалов, WebSocket и файлов. |
| `*Handler.endpoint` · строка 59 | Общая board-авторизация, no-store и разбор положительного ID. |
| `*Handler.sameOrigin` · строка 74 | Требует точное совпадение Origin с непустой настройкой. |
| `respond` · строка 82 | Кодирует JSON успешного ответа модуля доски. |
| `handleError` · строка 87 | Возвращает текстовую HTTP-ошибку доски без деталей БД. |
| `*Handler.solve` · строка 101 | Собирает JSON решалки с условиями, ответами ученика и ссылками досок. |

## internal/boardhttp/materials.go

[Открыть исходник](../../../backend/internal/boardhttp/materials.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `ea8e53f626fe38db2de8af57aaa4063c4dc8b6f8c14558691ef04d904ea456de`.
Типы: `materialLink`, `TaskPresentation`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `raster` · строка 28 | Определяет допустимое inline raster-изображение материала. |
| `PresentCondition` · строка 38 | Пересобирает безопасные HTML-теги и локальные ссылки артефактов. |
| `*Handler.conditionMaterial` · строка 134 | Проверяет teacher-версию либо позицию попытки и принадлежность артефакта. |
| `*Handler.serveMaterial` · строка 177 | Открывает относительный файл под DATA_ROOT через os.OpenRoot, выдаёт безопасно. |

## internal/boardhttp/socket.go

[Открыть исходник](../../../backend/internal/boardhttp/socket.go) · Разбор: [[Backend 08 — Доска и синхронизация]]. SHA-256 `adf5dbc3e0f5a8934a9dd46d5bcedc08a6ce04c027a695f7f9ca3bf8f5c7315c`.
Типы: `boardChange`, `rooms`, `frame`, `boardConnection`, `wireOperation`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*rooms.subscribe` · строка 32 | Регистрирует канал комнаты с лимитами; возвращает функцию отписки. |
| `*rooms.notify` · строка 67 | Передаёт delta другим соединениям комнаты без блокирующего ожидания. |
| `*Handler.upgrade` · строка 91 | Проверяет сессию/Origin/квоты/доступ, переключает HTTP в WebSocket. |
| `*Handler.serveBoard` · строка 123 | Основная петля кадров, metadata-проверок, heartbeat и лимита операций. |
| `*boardConnection.send` · строка 190 | Добавляет draft_owner, обновляет локальную seq/can_edit, пишет кадр с deadline. |
| `*boardConnection.authorized` · строка 197 | Повторно сверяет actor с сессией; при отзыве посылает access_revoked. |
| `*boardConnection.refreshSnapshot` · строка 206 | Проверяет сессию и перечитывает полный снимок. |
| `*boardConnection.loadSnapshot` · строка 213 | Читает текущую сцену/права из БД и отправляет полный кадр. |
| `*boardConnection.readMeta` · строка 228 | Перепроверяет сессию и дешёво читает seq/can_edit. |
| `*boardConnection.refresh` · строка 242 | При расхождении metadata отправляет снимок, иначе при необходимости heartbeat. |
| `*boardConnection.apply` · строка 256 | Обрабатывает wire-operation, переводит ошибки/повтор/конфликт в кадры и уведомления. |
| `readOperations` · строка 301 | Читает JSON WebSocket отдельной goroutine до ошибки/отмены. |
| `operationRejected` · строка 316 | Выделяет известные отказы операции для снимка с ошибкой. |

## internal/db/account_security.go

[Открыть исходник](../../../backend/internal/db/account_security.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]]. SHA-256 `27f104dcff895068722a20dd9ed84d68f1dabf26d8e15ff78a740fc93caa5034`.
Типы: `AccountSettings`, `TelegramProof`, `PasswordResetRequest`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanAccount` · строка 20 | Собирает разрешённые настройки, подставляет legacy username из email. |
| `*DB.GetAccountSettings` · строка 36 | Читает приватные настройки активного пользователя. |
| `*DB.UpdateAccountSettings` · строка 40 | Атомарно меняет username/согласие, сверяет auth_version и уникальность. |
| `useTelegramProof` · строка 81 | Удаляет истёкшие подписи и одноразово резервирует свежую в транзакции. |
| `*DB.LinkTelegram` · строка 97 | В той же транзакции потребляет proof и связывает уникальный Telegram ID. |
| `*DB.LoginTelegram` · строка 119 | Потребляет proof и читает активный связанный аккаунт, обновляя username Telegram. |
| `*DB.UnlinkTelegram` · строка 141 | Очищает Telegram/согласие, повышает auth_version. |
| `*DB.ChangePassword` · строка 151 | Меняет хеш при совпадении auth_version, отменяет reset и повышает версию доступа. |
| `*DB.ReservePasswordReset` · строка 172 | Резервирует минутный cooldown, возвращает user/email/auth_version/requested_at; не меняет действующую ссылку. |
| `*DB.ActivatePasswordReset` · строка 190 | Только после SMTP сохраняет новый hash/срок, если запрос ещё последний и auth_version не изменён. |
| `*DB.IsPasswordResetValid` · строка 207 | Проверяет существование активной неистёкшей ссылки по hash. |
| `*DB.ConsumePasswordReset` · строка 215 | Одноразовый UPDATE пароля с повторной проверкой срока и отзывом Telegram/сессий. |
| `*DB.GetStudentTelegramForTeacher` · строка 231 | Возвращает numeric ID только активного связанного согласившегося ученика. |

## internal/db/assignments.go

[Открыть исходник](../../../backend/internal/db/assignments.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `dfe70a449b10d12e68d7c09741a17255e9db53d716db239bab2c980d2febbcc2`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `activeLearningUser` · строка 17 | В транзакции проверяет активность/роль и удерживает пользователя FOR SHARE. |
| `*DB.learningTx` · строка 29 | Общий begin→проверка actor→действие→commit/rollback. |
| `scanAssignment` · строка 47 | Читает базовые поля, опциональные title/каталог/progress в Assignment. |
| `assignmentForActor` · строка 64 | Блокирует доступное назначение; учителю требует свою активную связь. |
| `runnableAssignment` · строка 81 | Проверяет active выдачи, связь и активного учителя; срок не ограничивает. |
| `sameDue` · строка 103 | Сравнивает необязательные сроки как моменты времени. |
| `sameGroup` · строка 106 | Сравнивает nullable ID групп. |
| `*DB.AssignWorksheet` · строка 109 | Индивидуальная оболочка distributeWorksheet с положительным student ID. |
| `*DB.AssignWorksheetToGroup` · строка 121 | Групповая оболочка distributeWorksheet с положительным group ID. |
| `*DB.distributeWorksheet` · строка 128 | Блокирует UUID выдачи, повторяет прежний результат либо атомарно создаёт снимок назначений. |
| `*DB.GetAssignment` · строка 234 | Проверяет доступ; загружает назначение, последнюю попытку, progress и допустимость напоминания. Обработчик дополнительно учитывает настройку бота. |
| `*DB.ListStudentAssignments` · строка 258 | Совместимая оболочка списка ученика без tab. |
| `*DB.ListStudentAssignmentsByTab` · строка 261 | Направляет запрос в ролевой listAssignments с tab. |
| `*DB.ListTeacherAssignments` · строка 264 | Направляет запрос в listAssignments от преподавателя. |
| `*DB.listAssignments` · строка 267 | SQL фильтров/ключевой пагинации с последней попыткой и progress. |
| `*DB.SetAssignmentStatus` · строка 333 | Проверяет enum/учителя/владение и меняет статус. |
| `*DB.CloseAssignment` · строка 350 | Внутренняя оболочка SetAssignmentStatus(closed). |
| `*DB.UpdateAssignmentDeadline` · строка 354 | Меняет nullable due_at собственного назначения; прошлый is_late не пересчитывает. |
| `scanAttempt` · строка 369 | Читает только метаданные попытки, без ответов/эталонов. |
| `attemptForActor` · строка 378 | Находит и блокирует сначала доступное назначение, затем попытку. |
| `createAttempt` · строка 391 | Проверяет лимит, создаёт следующий номер и пустые ответы всех позиций. |
| `*DB.StartOrResumeAttempt` · строка 410 | Возвращает последний draft либо создаёт новую попытку в лимите. |
| `*DB.ReopenAttempt` · строка 444 | Для учителя возвращает существующий draft или создаёт новый без обхода лимита. |
| `*DB.GetAttempt` · строка 473 | Возвращает доступные метаданные попытки через learningTx. |
| `*DB.ListAssignmentAttempts` · строка 482 | Возвращает историю доступного назначения по attempt_no↑. |

## internal/db/attempt_answers.go

[Открыть исходник](../../../backend/internal/db/attempt_answers.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `6d402aa86994473e41d796857fe804030016a31c218d61f6c5709ff9da0bd2e6`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `editableAttempt` · строка 14 | Требует собственный ученический draft и runnable назначения. |
| `*DB.SaveAnswer` · строка 32 | Проверяет данные/ревизию, поддерживает узкий безопасный повтор, сбрасывает оценки при записи. |
| `*DB.ClearAnswer` · строка 76 | Вызывает SaveAnswer с пустыми text/data и ожидаемой ревизией. |
| `autoGradeSubmitted` · строка 80 | SQL-сравнение short answers и автоматический 0 полностью пустых; manual сохраняется. |
| `*DB.SubmitAttempt` · строка 92 | Атомарно автопроверяет сохранённый draft, фиксирует сдачу/опоздание; повтор возвращает прежнее. |
| `teacherAttempt` · строка 125 | Проверяет, что доступная попытка принадлежит выдаче этого учителя. |
| `*DB.AutoGradeAnswer` · строка 137 | Проверяет текущую ревизию/тип, выставляет auto, не перетирает manual/reviewed. |
| `scoreMinor` · строка 167 | Переводит десятичные баллы в целые сотые для сравнения. |
| `*DB.ReviewAnswer` · строка 188 | Для submitted выставляет ручные балл/комментарий по актуальной ревизии. |
| `*DB.PublishAttemptResult` · строка 226 | Требует полной актуальной проверки, ставит reviewed и время публикации. |
| `*DB.GetAttemptAnswers` · строка 252 | Ученическая проекция с разрешённым моментом раскрытия result, без эталона. |
| `*DB.GetTeacherLiveState` · строка 300 | Учительская проекция сохранённых ответов и предварительного состояния/эталонов. |

## internal/db/board_files.go

[Открыть исходник](../../../backend/internal/db/board_files.go) · Разбор: [[Backend 08 — Доска и синхронизация]]. SHA-256 `381361d94c20f5f214de500c1575f5e0004ace682a6574acceb440cf2411825a`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `validateBoardFile` · строка 28 | Проверяет file_id/MIME/bytes/пиксельные размеры перед транзакцией. |
| `*DB.PutBoardFile` · строка 44 | Повтор тех же bytes безопасен; новый файл требует editable, квот и полного Decode. |
| `*DB.GetBoardFile` · строка 82 | Читает bytes только через цепочку доступа доски. |
| `checkBoardImages` · строка 94 | Требует, чтобы все fileId активных image-изменений существовали в этой доске. |

## internal/db/board_geometry.go

[Открыть исходник](../../../backend/internal/db/board_geometry.go) · Разбор: [[Backend 08 — Доска и синхронизация]]. SHA-256 `e7fde33ea431ad64ba9e07609807abf989fdf61b9ccce5141e3bd00142a9c732`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `validBoardGeometry` · строка 18 | Проверяет присутствующие координаты, текст, link, points и pressures. |
| `boardNumberInRange` · строка 61 | Требует JSON-число в конечных заданных границах. |
| `validBoardPoints` · строка 66 | Проверяет до 8192 пар ненулевых числовых координат в пределах. |
| `validBoardLink` · строка 80 | Разрешает ограниченные http/https или локальные пути, отклоняет опасные схемы/управляющие. |

## internal/db/boards.go

[Открыть исходник](../../../backend/internal/db/boards.go) · Разбор: [[Backend 08 — Доска и синхронизация]]. SHA-256 `58606cc4faa6922dd89010c9cf573d2f801520a3d0b2b7e4028afa1587603dbc`.
Типы: `BoardMeta`, `BoardSnapshot`, `BoardOperation`, `BoardOperationResult`, `BoardPayload`, `SolveAttempt`, `SolveTask`, `boardElement`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `boardEditable` · строка 69 | Сводит состояние попытки, назначения, связи и ученика к bool права редактирования. |
| `*DB.GetSolveAttempt` · строка 88 | Читает позиции и ответы, создаёт общую/отдельные доски под блокировкой попытки. |
| `findOrCreateBoard` · строка 149 | Возвращает/создаёт единственную board_links для attempt/nullable item. |
| `lockBoardAttempt` · строка 162 | По доске блокирует связанную попытку и определяет editable. |
| `*DB.GetBoardMeta` · строка 192 | Без write-lock читает seq и рассчитанное can_edit с проверкой доступа. |
| `*DB.GetBoard` · строка 199 | Читает snapshot/seq/can_edit с тем же фильтром доступа. |
| `*DB.ApplyBoardOperation` · строка 206 | Транзакционные UUID-квитанции, проверка поэлементных конфликтов, новая сцена и floor. |
| `parseBoardElement` · строка 312 | Регистрозависимо читает значимые JSON-поля, ID и разрешённый тип. |
| `parseBoardChanges` · строка 340 | Запрещает повторы ID и неверную геометрию в пакете. |
| `applyElements` · строка 357 | Заменяет/добавляет по ID, исключает deleted, сохраняет остальные элементы. |
| `compactBoardRevisions` · строка 392 | Продвигает floor и удаляет ненужные версии удалённых элементов. |

## internal/db/dashboard.go

[Открыть исходник](../../../backend/internal/db/dashboard.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `bc09b162ccb4233815b5e2e1cc6e178fb98e06a5a81286b74347067d907af7ae`.
Типы: `DashboardDay`, `TeacherDashboard`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.TeacherDashboard` · строка 20 | Один SQL: очередь по последней попытке и 7-дневная активность всех сдач МСК. |

## internal/db/db.go

[Открыть исходник](../../../backend/internal/db/db.go) · Разбор: [[Backend 01 — Запуск и HTTP]]. SHA-256 `b04c26bed4825182fd13240ce6f08faecfee635768cc76181f8ee0cc9c6016b0`.
Типы: `DB`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `New` · строка 17 | Создаёт пул PostgreSQL с 10 соединениями и стартовым Ping. |
| `*DB.Close` · строка 39 | Закрывает pgxpool. |

## internal/db/group_models.go

[Открыть исходник](../../../backend/internal/db/group_models.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `b633f2bdf6ec126918fd2d26e206f2ef404283dadc12a028461e4e4083b7fc11`.
Типы: `Group`, `NewGroup`, `NewInvitation`, `Invitation`. Поля — [[Backend 15 — Структуры данных]].

Только объявления данных; исполняемых именованных функций нет.

## internal/db/groups.go

[Открыть исходник](../../../backend/internal/db/groups.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `bd61dc628ef7810ed8faa651a390e64e13aa89cd7bf2e951973017306a878d4f`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanGroup` · строка 14 | Преобразует строку БД в Group. |
| `validateGroupInput` · строка 24 | Требует непустое имя; пустой subject превращает в NULL. |
| `*DB.CreateGroup` · строка 42 | Базовый метод создания активному учителю; HTTP использует расширенный метод с составом. |
| `*DB.GetGroup` · строка 64 | Читает группу по ID без удостоверения владельца; проверка лежит на caller. |
| `*DB.UpdateGroup` · строка 74 | Меняет имя/предмет своей active группы, exam сохраняет. |
| `*DB.ListTeacherGroups` · строка 89 | Базовый список active групп; HTTP использует модели представления. |
| `*DB.ArchiveGroup` · строка 112 | Ставит archived, сохраняет членства/историю; повтор уже архивной→not found. |
| `*DB.AddGroupMember` · строка 126 | Проверяет active группу/пользователей/связь; повтор членства безопасен. |
| `*DB.RemoveGroupMember` · строка 151 | Удаляет конкретное членство; сам метод не удостоверяет владельца группы. |
| `*DB.ListGroupMembers` · строка 163 | Читает active участников active группы через действующие связи. |

## internal/db/homework.go

[Открыть исходник](../../../backend/internal/db/homework.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `0df01ab244b131ac42f8d3da89c2c26ffef3b58aea7cce1f2a3a94844abe8fa6`.
Типы: `HomeworkProgress`, `HomeworkRow`, `HomeworkFilter`, `HomeworkPage`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.ListTeacherHomework` · строка 47 | Совместимая оболочка выбора tab deliveries/active. |
| `*DB.TeacherHomeworkPage` · строка 55 | Фильтрует вкладку, включая начатые draft, до курсора; deliveries разворачивает целиком. Exact distribution выбирает выдачу независимо от первой страницы. |

## internal/db/invitations.go

[Открыть исходник](../../../backend/internal/db/invitations.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `16acb1a12dd6be7920887db603393015955df8ff8dcf217a9455591feb5db52f`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanInvitation` · строка 16 | Читает приглашение без token_hash. |
| `validateTokenHash` · строка 28 | Требует 64 lowercase hex SHA-256. |
| `validateNewInvitation` · строка 38 | Проверяет ID/хеш/будущий срок и нормализует optional email. |
| `*DB.CreateInvitation` · строка 62 | Вставляет только активному учителю и его допустимой active группе. |
| `*DB.GetInvitationByTokenHash` · строка 86 | Внутренний поиск по хешу без возврата самого хеша. |
| `*DB.RevokeInvitation` · строка 101 | Отзывает только собственное pending приглашение. |
| `*DB.AcceptInvitation` · строка 117 | Блокирует одноразовое приглашение, проверяет срок/получателя, связывает и добавляет в группу. |

## internal/db/learning_models.go

[Открыть исходник](../../../backend/internal/db/learning_models.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `4d3821b8da8cd086d126608b3d875ed53bc30a30880936971200a272ca4811e4`.
Типы: `Assignment`, `Attempt`, `AnswerInput`, `SavedAnswer`, `AnswerGrade`, `StudentAnswer`, `TeacherAnswer`. Поля — [[Backend 15 — Структуры данных]].

Только объявления данных; исполняемых именованных функций нет.

## internal/db/lessons.go

[Открыть исходник](../../../backend/internal/db/lessons.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `a5c9bdeec5fc47434327b526f29c83f208b26227b8d2ae5e7d2aa2227f4951eb`.
Типы: `Lesson`, `LessonInput`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanLesson` · строка 39 | Различает teacher/student проекции и нормализует время в UTC. |
| `*DB.ListTeacherLessons` · строка 55 | Свой список по start_at в полуоткрытом интервале. |
| `*DB.ListStudentLessons` · строка 61 | Список по снимку участников и активной связи, без чужого состава. |
| `*DB.listLessons` · строка 71 | Проверяет активного actor и собирает список занятий. |
| `*DB.GetTeacherLesson` · строка 89 | Проверяет teacher и читает собственное занятие. |
| `getTeacherLesson` · строка 99 | SQL чтения своего занятия внутри существующей транзакции. |
| `*DB.CreateLesson` · строка 103 | Оболочка saveLesson с нулевым ID. |
| `*DB.UpdateLesson` · строка 107 | Проверяет положительный ID, вызывает saveLesson. |
| `*DB.saveLesson` · строка 114 | Валидация времени/адресата/ревизии, атомарное изменение и при необходимости замена участников. |
| `lessonRecipients` · строка 183 | Снимок доступного ученика либо active состава своей группы, пустая группа запрещена. |

## internal/db/models.go

[Открыть исходник](../../../backend/internal/db/models.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `47b2800d33576221b5940115e041a89c4fd2a63875cf80ccd9930ffb0d280223`.
Типы: `Task`, `TaskArtifact`, `AddTaskResult`, `TaskFilter`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `generateHash` · строка 60 | SHA-256 subject:task_number:content_text; без ответа, HTML и файлов. |

## internal/db/result_summary.go

[Открыть исходник](../../../backend/internal/db/result_summary.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `f3b274cc3976e009206ae14739789f335b8388b074f7f2cec7021d109b472b60`.
Типы: `ResultSummaryOptions`, `ResultMetrics`, `StudentResultMetrics`, `TaskNumberResultMetrics`, `ResultHistoryEntry`, `ResultSummary`, `ResultDay`, `ResultWeek`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.GetResultSummary` · строка 84 | Один согласованный SQL: доступ, опубликованные попытки, суммы, группировки и история. |

## internal/db/task_blocks.go

[Открыть исходник](../../../backend/internal/db/task_blocks.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `55e0325a83aca30bc8255b8093ff0a26f5efacfc73005aac2f3503341be34f9f`.
Типы: `RelatedTask`, `RelatedTaskBlock`, `taskBlockKey`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `taskBlock` · строка 29 | Проверяет диапазон номера и происхождение: явные metadata набора либо строгий канонический URL КЕГЭ с #20/#21. |
| `*DB.TaskRelatedBlocks` · строка 63 | Одним запросом догружает задачи конкретных наборов вне текущей страницы; исключает неоднозначные блоки, сортирует номера и отдаёт только текст/ID/номер. |

## internal/db/task_catalog.go

[Открыть исходник](../../../backend/internal/db/task_catalog.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `2c5df53152b39051ea0be0b0187f47052191ca54331cfec1dc2f0db14d4e0faf`.
Типы: `TaskCatalogPage`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.ListTasks` · строка 24 | Случайные текущие версии по общим фильтрам. |
| `*DB.ListTaskCatalog` · строка 33 | Упорядоченный каталог с фильтрами и keyset-курcором limit+1. |
| `taskReadLimit` · строка 76 | Нормализует внутренний лимит к 20 при выходе за 1…100. |
| `*DB.queryFilteredTasks` · строка 83 | Подставляет общие SQL-фильтры и заранее выбранный безопасный порядок/страницу. |

## internal/db/task_conditions.go

[Открыть исходник](../../../backend/internal/db/task_conditions.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `70e03c6f20fb4057305166f0f30f404f4ee3552aae9972c9ac9564eb9d2f264b`.
Типы: `ConditionArtifact`, `TaskCondition`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.TaskConditions` · строка 20 | Читает HTML версий и доступные локальные done-артефакты условия. |
| `*DB.AttemptItemVersion` · строка 67 | Проверяет доступ к попытке и соответствие позиции, возвращает закреплённую версию. |

## internal/db/task_pick.go

[Открыть исходник](../../../backend/internal/db/task_pick.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `26a8344b9d360a0eaf0ef5047653c8aeeb8200ad9759ba3924aeb550780ce850`.
Типы: `TaskRequirement`, `TaskPickRequest`, `TaskPickGroup`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `TaskDifficulty` · строка 13 | Читает разрешённую difficulty из metadata, остальное unknown. |
| `TaskPickRequest.validate` · строка 42 | Проверяет предмет/экзамен, группы запроса подбора, количества и исключения. |
| `*DB.PickTaskGroups` · строка 73 | Repeatable Read, конкретные сложности раньше wildcard, исключение повторных task ID. |

## internal/db/tasks.go

[Открыть исходник](../../../backend/internal/db/tasks.go) · Разбор: [[Backend 05 — Банк и материалы]]. SHA-256 `2c9b79f737326951d7d921e42bacdeb6bb927b72759f535ce68a9fb974f7a235`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `validateTask` · строка 51 | Требует URL/предмет/текст и неотрицательный номер задачи. |
| `prepareTask` · строка 69 | Trim входа, metadata по умолчанию, вычисление content_hash. |
| `validateAndPrepareAllTasks` · строка 85 | Подготавливает и валидирует всю пачку до транзакции. |
| `buildTaskArgs` · строка 95 | Собирает 12 аргументов общего task upsert. |
| `buildBatch` · строка 105 | Ставит upsert каждой задачи в pgx.Batch. |
| `executeBatch` · строка 114 | Выполняет пакет в переданной транзакции, прерывает при ошибке. |
| `scanTask` · строка 128 | Собирает задачу с полями текущей версии из SQL-строки. |
| `rowsToTasks` · строка 144 | Читает все Task из rows, проверяет ошибки итерации. |
| `validateArtifactKey` · строка 164 | Пустой ключ→main; разрешает 1…64 букв/цифр/_/-. |
| `validateArtifactType` · строка 179 | Проверяет тип image/svg/tikz/attachment/preview. |
| `validateArtifactStatus` · строка 191 | Проверяет enum статуса артефакта. |
| `isUniqueViolation` · строка 198 | Распознаёт PostgreSQL23505 для ограниченного retry. |
| `*DB.AddTask` · строка 204 | Upsert задачи/версии; повторяет 23505 до 3 дополнительных раз, возвращает ID и WasCreated. |
| `*DB.AddTasks` · строка 235 | Валидирует пачку, выполняет batch и фиксирует всё одной транзакцией. |
| `*DB.GetTask` · строка 265 | Читает задачу по ID с current_version, отсутствие→ErrNotFound. |
| `*DB.GetTasksByIDs` · строка 286 | Пакетное чтение текущих версий, порядок входных ID не гарантируется. |
| `*DB.CreatePendingArtifact` · строка 309 | Upsert намерения, сохраняет прежний done при checksum. |
| `*DB.CompleteArtifact` · строка 348 | Помечает существующий артефакт local/done после готового файла. |
| `*DB.UpdateArtifactStatus` · строка 386 | Меняет разрешённый статус, требует существующую тройку ключа. |
| `*DB.MarkExternal` · строка 416 | Помечает существующий материал external с URL, не скачивает его. |
| `*DB.FailArtifact` · строка 452 | Записывает failed/error_message для конкретного материала. |
| `*DB.GetArtifactsByVersionID` · строка 478 | Внутренний полный список артефактов версии с метаданными/путями. |

## internal/db/teacher_overview.go

[Открыть исходник](../../../backend/internal/db/teacher_overview.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `f92644193653629722b04f3afb686c07c67f20634942c19e675ab9ad1763a43b`.
Типы: `TeacherStudentsPage`, `TeacherGroupsPage`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.requireActiveTeacher` · строка 27 | Читает профиль и требует активного teacher. |
| `*DB.ListTeacherStudentsPage` · строка 43 | Получает активных учеников, считает total и фильтрует поиск в памяти. |
| `matchesTeacherStudent` · строка 65 | Подстрока q по имени/email/логину/Telegram/названиям групп. |
| `*DB.ListTeacherGroupsPage` · строка 82 | Считает полные status-счётчики и фильтрует группы в памяти. |
| `matchesTeacherGroup` · строка 116 | Подстрока q по названию/предмету группы. |

## internal/db/teacher_people.go

[Открыть исходник](../../../backend/internal/db/teacher_people.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `82ad7bdfeda4d9959c2bea30e624a01555a95cecd9e8795b797472ff56cab61f`.
Типы: `StudentCardSettings`, `StudentCardPatch`, `StudentBoardCard`, `GroupWorkRow`, `GroupWorkPage`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanStudentCard` · строка 34 | Собирает 5 приватных полей связи из SQL-строки. |
| `*DB.GetStudentCard` · строка 43 | Читает только активную связь двух активных пользователей. |
| `*DB.UpdateStudentCard` · строка 48 | Частичное обновление указателей; не переданные сохраняются, пустые очищаются. |
| `*DB.CreateTeacherStudent` · строка 59 | Вставляет нового student и приватную связь в одной транзакции. |
| `validGroupExam` · строка 86 | Проверяет пустой/oge/ege. |
| `*DB.CreateGroupWithMembers` · строка 89 | Создаёт группу и всех уникальных допустимых участников атомарно. |
| `*DB.UpdateGroupWithExam` · строка 134 | Меняет имя/предмет/exam своей active группы. |
| `*DB.ListTeacherBoardCards` · строка 160 | До 30 сохранённых досок; ограниченное preview, фильтр ученика/группы. |
| `*DB.ListGroupWork` · строка 205 | До 20 выдач; SQL собирает всех доступных получателей с личными статусами, сроками, последней попыткой и прогрессом. Общего статуса не выдумывает. |

## internal/db/teacher_students.go

[Открыть исходник](../../../backend/internal/db/teacher_students.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `4ff187e019ff725a51736306fc035a7fbe9bc8e8bb172e675616fc08ee77a1a0`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.LinkTeacherStudent` · строка 13 | Создаёт/восстанавливает active связь; caller обязан проверить разрешение. |
| `*DB.UnlinkTeacherStudent` · строка 37 | Ставит removed и удаляет состав групп учителя в одной транзакции. |
| `*DB.ListTeacherStudents` · строка 65 | Базовый список активных профилей связанных учеников. |
| `*DB.ListStudentTeachers` · строка 92 | Обратный внутренний список активных связанных учителей. |

## internal/db/teacher_views.go

[Открыть исходник](../../../backend/internal/db/teacher_views.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `e6da5f99ab2240644e7645fd1cb32cadc4943eacbc1c305c3029e05991aa7cb3`.
Типы: `StudentGroupView`, `TeacherStudentView`, `TeacherGroupMemberView`, `TeacherGroupView`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.ListTeacherStudentViews` · строка 26 | JOIN профилей/своих групп, сбор повторяющихся строк в массивы по ID. |
| `*DB.ListTeacherGroupViews` · строка 152 | JOIN active/archived групп с текущими активными связанными участниками. |

## internal/db/user_models.go

[Открыть исходник](../../../backend/internal/db/user_models.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]]. SHA-256 `caea18d0471cabc606af192f70b7e862538fe0ae2942293a40064aeeb1e43837`.
Типы: `User`, `NewUser`, `UserCredentials`. Поля — [[Backend 15 — Структуры данных]].

Только объявления данных; исполняемых именованных функций нет.

## internal/db/users.go

[Открыть исходник](../../../backend/internal/db/users.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]]. SHA-256 `942444774846b2d528299d29d2906414067eae2a2510065ed1494c516876e88a`.

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanPublicUser` · строка 20 | Читает публичные поля без password_hash, допускает дополнительные колонки. |
| `userDBError` · строка 30 | Переводит SQL no rows/unique/check/FK в ошибки предметного API. |
| `normalizeUserEmail` · строка 46 | Lowercase/trim, ParseAddress, запрещает display name вместо адреса. |
| `NormalizeUsername` · строка 55 | Lowercase/trim и единый regex3…32. |
| `legacyUsername` · строка 63 | Извлекает старый псевдоним из email local.test. |
| `validateNewUser` · строка 71 | Проверяет нормализованные поля, роль teacher/student, класс и обязательный хеш. |
| `*DB.CreateUser` · строка 100 | Транзакционная оболочка insertUser. |
| `insertUser` · строка 116 | Валидирует, резервирует пространство логинов и вставляет аккаунт в заданной транзакции. |
| `ensureUsernameAvailable` · строка 140 | Advisory lock общего пространства username и legacy alias, проверка конфликтов. |
| `*DB.GetUser` · строка 161 | Публичные поля + внутренняя auth_version, без хеша пароля. |
| `*DB.GetUserByEmail` · строка 173 | Внутренний поиск credentials по нормализованному email. |
| `*DB.GetUserForLogin` · строка 183 | Различает email, явный username и legacy local.test login. |
| `*DB.GetUserCredentials` · строка 196 | Внутреннее чтение credentials по ID; публичного маршрута нет. |
| `scanCredentials` · строка 201 | Читает только поля, необходимые аутентификации, с безопасным преобразованием ошибок. |
| `*DB.UpdateUserProfile` · строка 213 | Обновляет имя и явно переданный nullable класс. |
| `*DB.UpdateUserName` · строка 217 | Обновляет только имя, сохраняя класс. |
| `*DB.updateUserProfile` · строка 221 | SQL частичного поведения класса, проверки имени/роли/диапазона. |
| `*DB.DisableUser` · строка 240 | Мягко ставит disabled; публичного маршрута нет. |

## internal/db/worksheet_drafts.go

[Открыть исходник](../../../backend/internal/db/worksheet_drafts.go) · Разбор: [[Backend 06 — Варианты и конструктор]]. SHA-256 `a98be9e1916d228d2a05ce66d9468c459e870117a41078bcfe184106153af3ee`.
Типы: `DraftItem`, `DraftTask`, `SaveDraftInput`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `*DB.SaveWorksheetDraft` · строка 36 | Атомарно проверяет ревизию, заменяет все позиции, опционально публикует. |
| `*DB.GetWorksheetDraft` · строка 116 | Читает собственный draft/ревизию/задачи в одном scope блокировки. |

## internal/db/worksheets.go

[Открыть исходник](../../../backend/internal/db/worksheets.go) · Разбор: [[Backend 06 — Варианты и конструктор]]. SHA-256 `2b87880f50f27781a6940ef7a025333ab72f190dce9620c32eb6226ccb8872c7`.
Типы: `Worksheet`, `WorksheetItem`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `scanWorksheet` · строка 57 | Собирает метаданные варианта и ревизию. |
| `worksheetError` · строка 63 | Переводит no rows/unique/check/FK/numeric ошибки в предметные. |
| `worksheetText` · строка 79 | Trim и диапазоны длины названия/предмета. |
| `worksheetIDs` · строка 88 | Требует положительные ID владельца/варианта. |
| `*DB.CreateWorksheet` · строка 96 | Создаёт пустой draft активного teacher с допустимыми метаданными. |
| `*DB.GetWorksheet` · строка 108 | Читает вариант только владельцу и активному teacher. |
| `*DB.ListWorksheets` · строка 116 | Совместимая оболочка списка без дополнительных фильтров. |
| `*DB.ListFilteredWorksheets` · строка 120 | Фильтрует список; SQL вычисляет task_count и среднюю известную текущую сложность задач через закреплённые версии. |
| `*DB.mutateWorksheet` · строка 155 | Транзакция, проверка учителя/владельца, lock, при необходимости draftOnly. |
| `*DB.UpdateWorksheet` · строка 181 | Меняет метаданные draft, не допускает несовместимый предмет. |
| `*DB.PublishWorksheet` · строка 204 | Безопасный повтор published; draft публикует через publishWorksheet. |
| `*DB.ArchiveWorksheet` · строка 217 | Мягко архивирует вариант, повтор безопасен; назначения не закрывает. |
| `*DB.CloneWorksheet` · строка 228 | Копирует версии/позиции/настройки в новый draft, не историю выполнения. |
| `*DB.UpdateWorksheetItem` · строка 251 | Меняет баллы/settings позиции своего draft. |
| `*DB.AddWorksheetItem` · строка 272 | Проверяет закреплённую версию/предмет и добавляет позицию draft. |
| `*DB.ListWorksheetItems` · строка 306 | Читает позиции владельца по position под блокировкой варианта. |
| `*DB.RemoveWorksheetItem` · строка 331 | Удаляет позицию своего draft, не уплотняет порядок. |
| `*DB.ReorderWorksheetItems` · строка 349 | Проверяет полный набор ID, откладывает unique и назначает 1…N. |
| `publishWorksheet` · строка 376 | Требует непустой вариант, копирует эталоны/условия/часть, ставит published. |

## internal/db/workspace.go

[Открыть исходник](../../../backend/internal/db/workspace.go) · Разбор: [[Backend 09 — Статистика календарь workspace]]. SHA-256 `e7c290a47c1efded7ef39e32eeeaa097f9e98d0ab20cdd7cac03f3a27f305526`.
Типы: `WorkspaceContent`, `WorkspaceInput`, `WorkspaceFile`, `WorkspaceItem`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `workspaceTextOK` · строка 66 | Проверяет UTF-8, длину и отсутствие NUL. |
| `workspaceTitle` · строка 70 | Trim, непустое название≤150, без управляющих. |
| `workspaceContent` · строка 78 | Проверяет kind/content/ревизию и прямоугольную таблицу. |
| `workspaceFileInfo` · строка 119 | Нормализует basename, проверяет размер/расширение/MIME/PDF EOF/image header. |
| `scanWorkspaceItem` · строка 149 | Собирает метаданные, optional content и file. |
| `*DB.ListWorkspaceItems` · строка 169 | Метаданные своих записей без content, ID↓ с пагинацией. |
| `*DB.GetWorkspaceItem` · строка 194 | Полный материал только owner teacher. |
| `*DB.CreateWorkspaceItem` · строка 205 | Валидирует JSON-материал и сохраняет запись с revision1. |
| `*DB.UpdateWorkspaceItem` · строка 219 | Блокирует свою запись, проверяет revision/kind, меняет title/content и +1. |
| `*DB.CreateWorkspaceFile` · строка 247 | Валидирует файл, сохраняет bytes и метаданные в PostgreSQL. |
| `*DB.ReadWorkspaceFile` · строка 266 | Читает bytes только собственной записи kind=file. |

## internal/learningdata/dto.go

[Открыть исходник](../../../backend/internal/learningdata/dto.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `727ec231e348bde157da694cd8c20db3b07267f55df1bcac1f38a9a73202df70`.
Типы: `AssignmentDTO`, `AttemptDTO`, `TeacherAnswerDTO`, `AssignWorksheetRequest`, `AssignWorksheetToGroupRequest`, `UpdateStatusRequest`, `UpdateDeadlineRequest`, `SaveAnswerRequest`, `ReviewAnswerRequest`, `AutoGradeRequest`. Поля — [[Backend 15 — Структуры данных]].

Только объявления данных; исполняемых именованных функций нет.

## internal/learningdata/service.go

[Открыть исходник](../../../backend/internal/learningdata/service.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]]. SHA-256 `e094d7ff75244d13a1cc01e88a213d586c50898072b7d18bc56222b933fceeac`.
Типы: `Service`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `NewService` · строка 13 | Сохраняет переданный *db.DB в тонкой структуре Service, без подключения или SQL. |
| `*Service.AssignWorksheet` · строка 18 | Передаёт проверенный actor/параметры в db.AssignWorksheet; преобразует ответ в DTO. |
| `*Service.AssignWorksheetToGroup` · строка 27 | Передаёт проверенный actor/параметры в db.AssignWorksheetToGroup; преобразует ответ в DTO. |
| `*Service.ListTeacherAssignments` · строка 40 | Передаёт проверенный actor/параметры в db.ListTeacherAssignments; преобразует ответ в DTO. |
| `*Service.SetAssignmentStatus` · строка 53 | Передаёт проверенный actor/параметры в db.SetAssignmentStatus; сохраняет контракт/ошибку вызванного метода. |
| `*Service.UpdateAssignmentDeadline` · строка 58 | Передаёт проверенный actor/параметры в db.UpdateAssignmentDeadline; сохраняет контракт/ошибку вызванного метода. |
| `*Service.ReopenAttempt` · строка 63 | Передаёт проверенный actor/параметры в db.ReopenAttempt; преобразует ответ в DTO. |
| `*Service.ListAssignmentAttempts` · строка 72 | Передаёт проверенный actor/параметры в db.ListAssignmentAttempts; преобразует ответ в DTO. |
| `*Service.GetAttempt` · строка 85 | Передаёт проверенный actor/параметры в db.GetAttempt; преобразует ответ в DTO. |
| `*Service.AutoGradeAnswer` · строка 94 | Передаёт проверенный actor/параметры в db.AutoGradeAnswer; сохраняет контракт/ошибку вызванного метода. |
| `*Service.ReviewAnswer` · строка 99 | Передаёт проверенный actor/параметры в db.ReviewAnswer; сохраняет контракт/ошибку вызванного метода. |
| `*Service.PublishAttemptResult` · строка 104 | Передаёт проверенный actor/параметры в db.PublishAttemptResult; сохраняет контракт/ошибку вызванного метода. |
| `*Service.GetTeacherLiveState` · строка 109 | Передаёт проверенный actor/параметры в db.GetTeacherLiveState; преобразует ответ в DTO. |
| `*Service.ListStudentAssignments` · строка 122 | Совместимая оболочка метода того же Service с прежними параметрами. |
| `*Service.ListStudentAssignmentsByTab` · строка 126 | Передаёт проверенный actor/параметры в db.ListStudentAssignmentsByTab; преобразует ответ в DTO. |
| `*Service.StartOrResumeAttempt` · строка 139 | Передаёт проверенный actor/параметры в db.StartOrResumeAttempt; преобразует ответ в DTO. |
| `*Service.GetAttemptAnswers` · строка 148 | Передаёт проверенный actor/параметры в db.GetAttemptAnswers; сохраняет контракт/ошибку вызванного метода. |
| `*Service.SaveAnswer` · строка 153 | Передаёт проверенный actor/параметры в db.SaveAnswer; сохраняет контракт/ошибку вызванного метода. |
| `*Service.ClearAnswer` · строка 164 | Передаёт проверенный actor/параметры в db.ClearAnswer; сохраняет контракт/ошибку вызванного метода. |
| `*Service.SubmitAttempt` · строка 169 | Передаёт проверенный actor/параметры в db.SubmitAttempt; преобразует ответ в DTO. |
| `ToAssignmentDTO` · строка 178 | Явно переносит разрешённые поля модели в AssignmentDTO. JSON-имена определяет DTO, бизнес-правила здесь не вычисляются. |
| `ToAttemptDTO` · строка 202 | Явно переносит разрешённые поля модели в AttemptDTO. JSON-имена определяет DTO, бизнес-правила здесь не вычисляются. |
| `ToTeacherAnswerDTO` · строка 217 | Явно переносит разрешённые поля модели в TeacherAnswerDTO. Эталоны и внутренние оценки только для учительского ответа. |

## internal/teacherdata/dto.go

[Открыть исходник](../../../backend/internal/teacherdata/dto.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `437a799d2f0cb158e0460f329ea4c66122d03e3074673488f98a0f4a70501217`.
Типы: `ProfileDTO`, `StudentGroupDTO`, `StudentListItemDTO`, `StudentListResponse`, `GroupMemberDTO`, `GroupListItemDTO`, `GroupListResponse`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `ToProfileDTO` · строка 41 | Явно переносит разрешённые поля модели в ProfileDTO. Без password_hash, grade и внутренних security-полей. |

## internal/teacherdata/service.go

[Открыть исходник](../../../backend/internal/teacherdata/service.go) · Разбор: [[Backend 04 — Ученики и группы]]. SHA-256 `a79937ccdb5ce2f43e9101a5ef5a95f29b30a52aba2beb63cfc49b3c587b7dab`.
Типы: `Service`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `NewService` · строка 16 | Сохраняет переданный *db.DB в тонкой структуре Service, без подключения или SQL. |
| `*Service.GetProfile` · строка 20 | Передаёт проверенный actor/параметры в db.GetUser; преобразует ответ в DTO. |
| `*Service.GetTeacherStudents` · строка 30 | Передаёт проверенный actor/параметры в db.ListTeacherStudentsPage; преобразует ответ в DTO. |
| `*Service.GetTeacherGroups` · строка 46 | Передаёт проверенный actor/параметры в db.ListTeacherGroupsPage; преобразует ответ в DTO. |
| `ToStudentDTO` · строка 61 | Явно переносит разрешённые поля модели в StudentDTO. Добавляет инициалы и список своих групп. |
| `ToGroupDTO` · строка 81 | Явно переносит разрешённые поля модели в GroupDTO. Добавляет участников и member_count. |
| `avatarLetter` · строка 107 | Первая Unicode-буква trimmed имени в верхнем регистре. |

## internal/worksheetdata/dto.go

[Открыть исходник](../../../backend/internal/worksheetdata/dto.go) · Разбор: [[Backend 06 — Варианты и конструктор]]. SHA-256 `3373ccb346a5485bdc5dbeefbf159d1f7c8bef052cf96005235666f3dcc8f189`.
Типы: `WorksheetDTO`, `WorksheetItemDTO`, `WorksheetDetailDTO`, `WorksheetListResponse`, `CreateWorksheetRequest`, `UpdateWorksheetRequest`, `AddWorksheetItemRequest`, `UpdateWorksheetItemRequest`, `ReorderWorksheetItemsRequest`, `CloneWorksheetRequest`. Поля — [[Backend 15 — Структуры данных]].

Только объявления данных; исполняемых именованных функций нет.

## internal/worksheetdata/service.go

[Открыть исходник](../../../backend/internal/worksheetdata/service.go) · Разбор: [[Backend 06 — Варианты и конструктор]]. SHA-256 `17410099760ad8775207950e9391c43d8e1062953f3fe6f76210d6ce0770b215`.
Типы: `Service`. Поля — [[Backend 15 — Структуры данных]].

| Функция / начало | Что конкретно делает |
| --- | --- |
| `NewService` · строка 13 | Сохраняет переданный *db.DB в тонкой структуре Service, без подключения или SQL. |
| `*Service.CreateWorksheet` · строка 18 | Передаёт проверенный actor/параметры в db.CreateWorksheet; преобразует ответ в DTO. |
| `*Service.GetWorksheet` · строка 27 | Передаёт проверенный actor/параметры в db.GetWorksheet, db.ListWorksheetItems; преобразует ответ в DTO. |
| `*Service.ListWorksheets` · строка 40 | Совместимая оболочка метода того же Service с прежними параметрами. |
| `*Service.ListFilteredWorksheets` · строка 44 | Передаёт проверенный actor/параметры в db.ListFilteredWorksheets; преобразует ответ в DTO. |
| `*Service.UpdateWorksheet` · строка 57 | Передаёт проверенный actor/параметры в db.UpdateWorksheet; сохраняет контракт/ошибку вызванного метода. |
| `*Service.PublishWorksheet` · строка 62 | Передаёт проверенный actor/параметры в db.PublishWorksheet, db.GetWorksheet; преобразует ответ в DTO. |
| `*Service.ArchiveWorksheet` · строка 74 | Передаёт проверенный actor/параметры в db.ArchiveWorksheet; сохраняет контракт/ошибку вызванного метода. |
| `*Service.CloneWorksheet` · строка 79 | Передаёт проверенный actor/параметры в db.CloneWorksheet; преобразует ответ в DTO. |
| `*Service.AddWorksheetItem` · строка 88 | Передаёт проверенный actor/параметры в db.AddWorksheetItem; преобразует ответ в DTO. |
| `*Service.UpdateWorksheetItem` · строка 103 | Передаёт проверенный actor/параметры в db.UpdateWorksheetItem; сохраняет контракт/ошибку вызванного метода. |
| `*Service.RemoveWorksheetItem` · строка 108 | Передаёт проверенный actor/параметры в db.RemoveWorksheetItem; сохраняет контракт/ошибку вызванного метода. |
| `*Service.ReorderWorksheetItems` · строка 113 | Передаёт проверенный actor/параметры в db.ReorderWorksheetItems; сохраняет контракт/ошибку вызванного метода. |
| `ToWorksheetDTO` · строка 118 | Явно переносит разрешённые поля модели в WorksheetDTO. JSON-имена определяет DTO, бизнес-правила здесь не вычисляются. |
| `ToWorksheetItemDTO` · строка 135 | Явно переносит разрешённые поля модели в WorksheetItemDTO. nil settings заменяется на {}. |
| `ToWorksheetDetailDTO` · строка 150 | Явно переносит разрешённые поля модели в WorksheetDetailDTO. Вкладывает метаданные и позиции, [] вместо nil. |
