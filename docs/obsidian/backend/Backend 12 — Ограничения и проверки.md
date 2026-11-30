---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-11-30
---

# Ограничения и проверки


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

## Этот документ различает три вида утверждений


**«Реализовано»** — найдены исполняемый путь и SQL/файл, описан результат. **«Проверено сейчас»** — команда действительно выполнена на этом рабочем дереве. **«Требуется для MVP»** — продуктовый критерий, а не работающий код. Исторические отчёты в других документах не заменяют две первые проверки.

## Текущий результат проверки


30.11.2026 в рамках подготовки этой карты выполнен `go test ./...` из backend с временным GOCACHE, **без EDTECH_TEST_DSN и без запуска служб**. Результат: `cmd/server` не собрался:

```text
cmd/server/integrations_test.go:125:12: undefined: testSMTP
FAIL .../backend/cmd/server [build failed]
```

В `TestPasswordRecoveryDeliveryExpiryAndSingleUseHTTP` остался вызов helper, определения в текущих исходниках нет. Отсутствующие тестовые файлы не восстановлены: задача меняет документацию. Это проблема сборки **тестового пакета**, сама по себе не доказывает ошибку сборки production-сервера.

Остальные пакеты в этом запуске сообщили ok/cached/no test files. Это **не прогон интеграционных сценариев с PostgreSQL**: они требуют EDTECH_TEST_DSN и без него пропускаются. Предыдущие проверки 69 HTTP/20 экранов и успешные SMTP/TLS-тесты относятся к прошлому состоянию рабочего дерева; их нельзя выдавать за успешную проверку нынешнего набора тестов.

Для самих заметок проверены: полный список производственных файлов/функций/типов через Go AST, зарегистрированные маршруты, обе стороны всех 18 миграций, ссылки на исходники и заголовки заметок, узлы/связи Canvas и соответствие snapshot-хешей. Проверяется также отсутствие переполнения текста в вспомогательной визуализации Canvas. Открытие в установленном Obsidian отдельно не проверено.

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
| Связанные блоки |Нет related_block в publicTasks и совместной автозамены. |Диапазон номера на фронте не гарантирует общую исходную задачу. |
| Каталог |Без q полнотекстового поиска. |Не приписывать поисковое поле SQL, которого нет. |
| Списки учеников/групп |Поиск в памяти, без пагинации. |Счётчики до фильтра, возможная нагрузка с ростом данных. |
| Групповые работы |Одна строка-представитель distribution. |Не общий статус группы и не прогресс всех учеников. |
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

Отдельная `/teacher/crm/` пока показывает not_connected; карточки учеников/групп в других разделах работают. В WorksheetDTO нет difficulty, хотя список вариантов умеет его читать. Общие materials связанного блока не возвращаются и не отображаются отдельным набором. Это реальные неполные контракты/действия, не оставшиеся серверные заглушки из удалённого файла.

## Какие тесты лежат в коде


Точный перечень файлов и Test-функций генерируется ниже в этой заметке. Наличие теста не означает, что он выполнен или что соответствующий модуль полностью покрыт. Для DB/HTTP интеграции нужны отдельная `_test` БД, миграции и EDTECH_TEST_DSN. Тесты нельзя направлять на рабочую БД.

## Границы этой задачи


Изменены только заметки, Canvas и ссылки документации. Не менялись роли, API, схема, код модулей, существующие пользовательские правки и удалённые тесты. Не было импорта банка, реальной отправки Telegram/SMTP, подключения к предметной БД/VPS или развёртывания. Полная приёмка всего первоначального банка и сценариев MVP остаётся отдельной работой по [mvp.md](../../mvp.md).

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

### backend/cmd/server/integrations_test.go


[Исходник](../../../backend/cmd/server/integrations_test.go)

- `TestTelegramBindingRemindersAndSessionRevocationHTTP`
- `TestPasswordRecoveryDeliveryExpiryAndSingleUseHTTP`

### backend/cmd/server/lessons_test.go


[Исходник](../../../backend/cmd/server/lessons_test.go)

- `TestLessonDateRangeUsesMoscowMidnight`
- `TestLessonDateRangeRejectsInvalidDates`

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

