---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-01
---

# Ограничения и проверки


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

## Этот документ различает три вида утверждений


**«Реализовано»** — найдены исполняемый путь и SQL/файл, описан результат. **«Проверено сейчас»** — команда действительно выполнена на этом рабочем дереве. **«Требуется для MVP»** — продуктовый критерий, а не работающий код. Исторические отчёты в других документах не заменяют две первые проверки.

## Текущий результат проверки


01.12.2026 на тогдашнем рабочем дереве выполнены проверки:

- `go test -count=1 ./...` с отдельной PostgreSQL и EDTECH_TEST_DSN: интеграционные сценарии не пропущены.
- `go test -race -count=1 ./cmd/server ./internal/db` и `go vet ./...`.
- Django: 81 тест, `manage.py check`, `collectstatic --noinput`, `pip check`.
- Восстановлен локальный testSMTP: проверены реальная TLS/STARTTLS-передача и отказ от plaintext. Telegram тоже имитируется локальным HTTP-сервером; внешней отправки не было.
- 40 реальных HTTP-запросов к локальному Go с синтетической групповой выдачей за первой страницей, разными сроками, начатым черновиком, difficulty и related_block.

Firefox: 16 действительных экранов обеих ролей на 1440 и 390 CSS px, включая прямую выдачу, lesson в очереди, группу, банк с раскрытым common_text и варианты. Измерены DOM/ширина, проверена консоль, просмотрены скриншоты: переполнения страницы и ошибок JavaScript нет. Функциональные ресурсы загружаются; существующий /favicon.ico возвращает 404 и учитывался отдельно. Ещё 13 реальных HTTP-запросов прошли формы Django с CSRF: два ответа, сдача, публикация, удаление срока; своевременность не изменилась. Итого 53 целевых HTTP-запроса плюс браузерные загрузки. Исторические проверки 30.11 не считаются доказательством нового кода. Тесты и локальный запуск используют только отдельную временную БД, DATA_ROOT и UPLOAD_DIR; рабочая БД/VPS не затронуты.

Снимок от 08.12.2026 включает 84 производственных файла, 544 функции и метода, 181 тип, 32 пары миграций и 126 зарегистрированных маршрутов. SHA-256, строки, поля и JSON-теги сверены с исходниками. Скрипт `check_map.py` прошёл проверку в Windows, подтвердил разрешение ссылок и структуру Canvas. Результаты прошлых запусков тестов относятся к указанным в них версиям.

## Ограничения, которые влияют на понимание работающего кода


| Область | Сейчас | Следствие |
| --- | --- | --- |
| Сессии |Map Go, 24 часа. |Рестарт требует входа, несколько процессов не делят сессии. |
| HTTP-сервер |ListenAndServe без выделенного graceful shutdown/серверных deadline. |Нельзя считать эксплуатационную устойчивость полностью настроенной. |
| Ошибки |Многие разные 409 →«Запись уже существует». |Причину нужно различать по действию/коду, текст не точен. |
| Дедлайн |Не закрывает runnableAssignment. |Просроченная сдача допустима; списки и разрешения имеют разные правила. |
| Повтор попытки |Start после submitted может создать новую при свободном лимите. |Повтор кнопки start — не всегда прежняя попытка. |
| Проверка |Строковое сравнение + ручная оценка. |Нет математического анализатора/ИИ. |
| Фото |Сигнатура MIME и bytes на диске, без Decode/размеров пикселей. |Не те же гарантии, что у board_files. |
| Workspace файл |PDF EOF/тип, image DecodeConfig. |Нет полного PDF-парсера, полного image.Decode, общего сканера файлов. |
| Файлы |Нет общей уборки сирот. |Удаление ссылки не всегда освобождает место. |
| Конструктор |Draft API с ревизией, старый CRUD без неё. |Не все записи защищены от устаревшей вкладки одинаково. |
| Импорт КЕГЭ |Версия и артефакты отдельными записями. |При сбое возможна частичная видимость; критерий атомарности MVP не полностью выполнен. |
| Версии банка |Повтор текста меняет answer/solution, но не HTML; task метаданные частично перезаписываются. |Не полностью неизменяемая история; снимки варианта важны. |
| Школково |Нет ввода condition_html и регистрации материалов в Go-команде. |HTML/изображения сборщика сами не подключаются. |
| Связанные блоки |related_block по доказуемому происхождению; без общих materials/автозамены. |У старого ОГЭ без идентификатора набора поле опускается; номер сам по себе не доказывает связь. |
| Каталог |Без q полнотекстового поиска. |Не приписывать поисковое поле SQL, которого нет. |
| Списки учеников/групп |Поиск в памяти, без пагинации. |Счётчики до фильтра, возможная нагрузка с ростом данных. |
| Групповые работы |Все доступные recipients, личные status/due_at/progress. |Общего статуса нет; сводка «сдано X из Y», состав учитывает действующие права. |
| Исторические сроки |had_deadline фиксируется при новых сдачах; старая недоказуемая история NULL. |timing_unknown не входит в проценты своевременности; перенос срока больше не меняет историю. |
| Сложность варианта |По закреплённым версиям читается текущая difficulty задачи. |Изменение metadata банка может изменить сложность старого варианта. |
| Календарь |Нет проверки пересечений, delete/cancel API. |Возможны совпадающие занятия. |
| Workspace |Plain text, строки таблицы, без формул/delete/совместной записи. |Не полноценный офисный редактор. |
| Доска |Поэлементные конфликты, ограниченные квитанции. |Нет CRDT, бесконечной истории и воспроизведения всех версий. |
| Много процессов доски |Комнаты локальные; изменения видны через metadata polling. |Нет общего pub/sub, сессии остаются отдельным ограничением. |
| Внешняя доставка |Конфигурация, in-memory письма и лимиты. |Нет durable outbox, exactly-once и гарантированного повтора после рестарта. |
| Защита входа |Нет общего rate-limit/постоянного журнала входов. |Не считать задачу безопасного публичного выпуска законченной. |

## Готовый API, который фронт ещё не вызывает отдельным действием


1. Отзыв приглашения: DELETE `/teacher/invitations/{id}`.
2. Учительское повторное открытие: POST `/assignments/{id}/reopen`.
3. Полная очистка ответа: DELETE `/attempts/{id}/answers/{item}` с revision. PUT сохранения существует и используется.

Проверено по запросам модулей Django и JS, а не по одному поиску слова endpoint в шаблоне. Работа над ошибками, напротив, **вызывает существующие API из Django**, отдельная ручка Go для неё не требуется.

Отдельная `/teacher/crm/` пока показывает not_connected; карточки учеников/групп в других разделах работают. Список WorksheetDTO возвращает difficulty, а каталог — доказуемые related_block. Общие materials связанного блока не возвращаются и не отображаются отдельным набором. Это реальные неполные контракты/действия, не оставшиеся серверные заглушки из удалённого файла.

## Какие тесты лежат в коде


Точный перечень файлов и Test-функций генерируется ниже в этой заметке. Наличие теста не означает, что он выполнен или что соответствующий модуль полностью покрыт. Для DB/HTTP интеграции нужны отдельная `_test` БД, миграции и EDTECH_TEST_DSN. Тесты нельзя направлять на рабочую БД.

## Границы этой задачи


Изменены Go, минимальное подключение Django и документация по согласованному плану: групповые ДЗ/прямые ссылки, lesson до пагинации, данные напоминания, difficulty/related_block, неизменяемая своевременность и восстановление пароля. Добавлен один nullable столбец в миграции 19; миграция применена только к отдельной тестовой БД. Зависимости/фреймворки не добавлялись. Не было массового импорта банка, реальной отправки Telegram/SMTP, подключения к рабочей предметной БД/VPS, коммита или развёртывания. Полная приёмка первоначального банка и всего MVP остаётся отдельной работой по [mvp.md](../../mvp.md).

## Перечень тестовых файлов текущего дерева

### backend/cmd/kompege/content_test.go

[Исходник](../../../backend/cmd/kompege/content_test.go)

- `TestSaveTaskMaterials`
- `TestMaterialRedirectCannotLeaveSource`
- `TestPrepareExamSubtaskPreservesCommonPrompt`
- `TestPreparePracticalTaskUsesSeparateBoard`
- `TestExtractTables`
- `TestSubtaskWithoutDifficulty`
- `TestInlineImagePreserved`
- `TestImageOnly`
- `TestInvalidFiles`
- `TestSourceProvenance`
- `TestMissingAnswerRejected`

### backend/cmd/server/connected_api_test.go

[Исходник](../../../backend/cmd/server/connected_api_test.go)

- `TestCardsWorkspaceAndCredentialsHTTP`
- `TestPublishedStatisticsGroupWorkAndBoardsHTTP`

### backend/cmd/server/handoff_test.go

[Исходник](../../../backend/cmd/server/handoff_test.go)

- `TestExactDistributionAndLessonFilterHTTP`
- `TestDeadlineTimingSurvivesDeadlineChangesHTTP`
- `TestWorksheetDifficultyUsesSelectedTasksCurrentLevelsHTTP`
- `TestRelatedBlocksUseProvenanceAndNeverExposeAnswersHTTP`

### backend/cmd/server/integrations_test.go

[Исходник](../../../backend/cmd/server/integrations_test.go)

- `TestTelegramBindingRemindersAndSessionRevocationHTTP`
- `TestPasswordRecoveryDeliveryExpiryAndSingleUseHTTP`

### backend/cmd/server/lessons_test.go

[Исходник](../../../backend/cmd/server/lessons_test.go)

- `TestLessonDateRangeUsesMoscowMidnight`
- `TestLessonDateRangeRejectsInvalidDates`

### backend/cmd/server/mail_test.go

[Исходник](../../../backend/cmd/server/mail_test.go)

- `TestResetMailerRequiresEncryptedDelivery`

### backend/internal/boardhttp/integration_test.go

[Исходник](../../../backend/internal/boardhttp/integration_test.go)

- `TestBoardCollaborationPostgres`

### backend/internal/boardhttp/materials_test.go

[Исходник](../../../backend/internal/boardhttp/materials_test.go)

- `TestPresentConditionKeepsTableAndReplacesImageSource`

### backend/internal/db/account_security_test.go

[Исходник](../../../backend/internal/db/account_security_test.go)

- `TestUsernameReservesLegacyAliasesSQLIntegration`
- `TestTelegramBindingIsUniqueAndProofIsSingleUseSQLIntegration`
- `TestTelegramRemindersRequireStudentConsentSQLIntegration`
- `TestPasswordResetSingleUseAndRevokesAccessSQLIntegration`
- `TestUpdateUserNamePreservesGradeSQLIntegration`
- `TestResetActivationCannotRestoreConsumedOrSupersededAccess`

### backend/internal/db/block1_integration_test.go

[Исходник](../../../backend/internal/db/block1_integration_test.go)

- `TestUsersSQLIntegration`
- `TestGroupSecuritySQLIntegration`
- `TestConcurrentInvitationSQLIntegration`

### backend/internal/db/boards_test.go

[Исходник](../../../backend/internal/db/boards_test.go)

- `TestBoardCompactionPreservesRecentDeletions`
- `TestValidateBoardFileRejectsDisguisedAndOversizeContent`
- `TestBoardObjectKeysMatchBrowserAndLimitSurvivesDeletion`
- `TestBoardGeometryRejectsMalformedCoordinatesAndLinks`
- `TestBoardStorageIntegration`

### backend/internal/db/feedback_mode_test.go

[Исходник](../../../backend/internal/db/feedback_mode_test.go)

- `TestAssignmentFeedbackModes`

### backend/internal/db/group_models_test.go

[Исходник](../../../backend/internal/db/group_models_test.go)

- `TestValidateGroupInput`
- `TestValidateInvitation`

### backend/internal/db/groups_integration_test.go

[Исходник](../../../backend/internal/db/groups_integration_test.go)

- `TestGroupInvitationIntegration`

### backend/internal/db/homework_test.go

[Исходник](../../../backend/internal/db/homework_test.go)

- `TestHomeworkPaginatesWholeDistributionsAndFiltersBeforePaging`

### backend/internal/db/lessons_test.go

[Исходник](../../../backend/internal/db/lessons_test.go)

- `TestLessonRecipientsAndRevisionSQL`
- `TestLessonRecipientRevocationSQL`
- `TestLessonRejectsInvalidRecipientOrIntervalBeforeWrite`

### backend/internal/db/result_summary_test.go

[Исходник](../../../backend/internal/db/result_summary_test.go)

- `TestPublishedResultSummaryIntegration`

### backend/internal/db/submission_deadline_test.go

[Исходник](../../../backend/internal/db/submission_deadline_test.go)

- `TestDeadlineMigrationDoesNotGuessOldOnTimeSubmissions`

### backend/internal/db/task_catalog_test.go

[Исходник](../../../backend/internal/db/task_catalog_test.go)

- `TestTaskCatalogFiltersBeforePaginationAndFindsExactID`
- `TestPickTaskGroupsSeparatesLevelsAndReportsShortage`

### backend/internal/db/teacher_overview_test.go

[Исходник](../../../backend/internal/db/teacher_overview_test.go)

- `TestTeacherStudentSearch`
- `TestTeacherGroupSearch`

### backend/internal/db/teacher_people_test.go

[Исходник](../../../backend/internal/db/teacher_people_test.go)

- `TestTeacherCardSettingsAndGroupAtomicity`

### backend/internal/db/user_models_test.go

[Исходник](../../../backend/internal/db/user_models_test.go)

- `TestNormalizeUserEmail`
- `TestValidateNewUser`
- `TestNormalizeUsername`

### backend/internal/db/worksheet_drafts_test.go

[Исходник](../../../backend/internal/db/worksheet_drafts_test.go)

- `TestWorksheetDraftPersistence`

### backend/internal/db/workspace_test.go

[Исходник](../../../backend/internal/db/workspace_test.go)

- `TestWorkspaceValidatesContentAndFiles`
- `TestWorkspacePersistenceOwnershipAndRevision`

### backend/internal/teacherdata/dto_test.go

[Исходник](../../../backend/internal/teacherdata/dto_test.go)

- `TestToProfileDTO`
- `TestEmptyStudentListJSON`
- `TestAvatarLetter`

### backend/internal/teacherdata/integration_test.go

[Исходник](../../../backend/internal/teacherdata/integration_test.go)

- `TestTeacherDataIntegration`

### backend/internal/teacherdata/service_test.go

[Исходник](../../../backend/internal/teacherdata/service_test.go)

- `TestEmptyGroupListJSON`
- `TestGroupItemPublicFields`
- `TestAvatarLetterIsNotNameParser`
- `TestStudentDTOEmptyGroups`

