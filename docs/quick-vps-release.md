# Lentium: локальный запуск и быстрый релиз VPS

Для контейнера с Supervisor см. [порядок работы с team8](team8.md). Инструкции ниже относятся к VPS с systemd.

Переезд на чистый сервер описан в [отдельной инструкции](move-vps.md). Для обычных обновлений `deploy.sh` использует `--host HOST`, затем `EDTECH_VPS_HOST`, по умолчанию `edtech.promodetector.top`. До первой передачи сверьте и сохраните ключ SSH выбранного адреса. При смене IP указывайте новый проверенный IP явно в плане и в запуске.

Целевая схема этой версии **41**. Переход с подтверждённой схемы 32 включает условия CRM (33), отдельное разрешение на вход через Telegram (34), план занятий и заметки (35), подготовку урока (36), автора публикации результата (37), видео и документы базы знаний (38–39), аватарки (40), сессии и поиск (41). Скрипт проверяет маркеры и отпечаток исходной схемы. Не применяйте дамп локальной тестовой БД к серверу.

Для выпуска из рабочей ветки достаточно отправить её командой `git push` и передать полный SHA проверенного коммита в `deploy.sh`. Архив создаётся из локального коммита. Слияние с main для этого не требуется. При изменении схемы используйте [режим с миграциями](#4-обновление-схемы-до-41).


Для людей и ИИ-помощников. Все команды — Bash / Git Bash. Два существующих скрипта имеют разные назначения:

| Команда | Где | Что делает |
|---|---|---|
| bash run.sh --setup | Компьютер | Подготавливает Python и доску, запускает локальный Go и Django |
| bash run.sh | Компьютер | Запускает ранее подготовленную локальную версию |
| bash deploy.sh --plan | Компьютер | Проверяет локальный коммит и показывает SHA без сети |
| bash deploy.sh | Компьютер | После подтверждения собирает, резервирует и обновляет HTTPS-стенд |
| bash deploy.sh --sha FULL_SHA --yes | Компьютер | Выкладывает конкретный согласованный локальный коммит без повторного вопроса |

Прежний подробный регламент: [deployment-vps.md](deployment-vps.md). Он содержит исторические шаги первого релиза и проверки банка. На VPS нет необходимости выполнять run.sh или git pull.

## 1. Локальная разработка

Нужны Go, Python 3.12–3.14, Bash, curl, Node.js и npm. Для Windows используется Git Bash и frontend/.venv/Scripts/python.exe; для Linux/WSL — frontend/.venv/bin/python. В Git Bash на Windows нужна подготовленная отдельная локальная PostgreSQL по TCP; Unix-сокет локального кластера Windows не используется.

При первом запуске или изменении зависимостей/исходников доски:

~~~bash
bash run.sh --setup
~~~

В последующие разы:

~~~bash
bash run.sh
~~~

На подготовленном Windows-стенде Льва с локальной демо-БД используется одна команда из Git Bash:

~~~bash
bash /d/progect/GO-Edtech-project-codex/local-demo-20261201/start-8080.sh --setup
~~~

Этот вспомогательный скрипт находится вне репозитория. Он поднимает локальный Docker и существующий контейнер PostgreSQL, ждёт готовности демо-БД и передаёт `--setup` штатному `run.sh`. Для преобразования PPTX он использует доступные LibreOffice и Poppler. Если каталог или контейнер отличаются, используйте настройку через `DATABASE_URL` ниже.

Открыть http://127.0.0.1:8080/login/, остановка Ctrl+C. Go и Django слушают 127.0.0.1:8080 и :8000. Скрипт проверяет порты, готовность /health и /login/, завершает только запущенные им процессы.

Без DATABASE_URL на Linux/WSL используется локальный кластер data/postgres с Unix-сокетом и отключённым TCP. Установленные initdb, pg_ctl, psql, createdb должны быть в PATH; запускать не от root. Все up-миграции применяются одной транзакцией только к пустой public-схеме. Если БД уже существует, автоматических изменений схемы нет. Перед изменением схемы проверить текущие миграции и сделать копию. При внешней локальной БД скрипт также никогда не применяет миграции автоматически.

Для Windows/Git Bash, если отдельная БД уже подготовлена, перед запуском экспортировать её URL:

~~~bash
export DATABASE_URL='postgresql://LOCAL_USER:LOCAL_PASSWORD@127.0.0.1:15432/LOCAL_DB?sslmode=disable'
bash run.sh --setup
~~~

Замените `LOCAL_*` локальными значениями. Храните `DATABASE_URL` в локальном окружении. Из `.env` скрипт читает параметры [Telegram и восстановления доступа](telegram-login.md) и [Google Календаря](google-calendar.md). Для локальной проверки используйте отдельного бота, чтобы не забирать подтверждения входа у сервера. Проверка `run.sh` допускает локальный TCP URL, исключает `edtech_stage_db` и параметры, перенаправляющие соединение на другой host/port/dbname. Проверяйте фактическое подключение перед запуском. Для локальной разработки требуется отдельная БД.

Если БД ещё нет, пример нового отдельного Docker Compose проекта из корня репозитория (порт и пароль ниже только для локальной разработки; при занятом порте выбрать свободный):

~~~bash
export POSTGRES_USER=edtech_local POSTGRES_PASSWORD=edtech_local_dev_only
export POSTGRES_DB=edtech_local_dev POSTGRES_PORT=15439
docker compose -p edtech-local up -d postgres
docker compose -p edtech-local exec -T postgres pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB"
~~~

Продолжать только после готовности PostgreSQL. Для **новой пустой** БД выполнить:

~~~bash
(
    set -euo pipefail
    tables="$(docker compose -p edtech-local exec -T postgres psql -XAt -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM pg_tables WHERE schemaname='public'")"
    [[ "$tables" == 0 ]] || { echo 'STOP: БД не пуста; миграции вручную'; exit 1; }
    for file in backend/internal/db/migrations/*.up.sql; do cat "$file"; printf '\n'; done |
        docker compose -p edtech-local exec -T postgres psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 --single-transaction -f -
)
~~~

Затем:

~~~bash
export DATABASE_URL="postgresql://$POSTGRES_USER:$POSTGRES_PASSWORD@127.0.0.1:$POSTGRES_PORT/$POSTGRES_DB?sslmode=disable"
bash run.sh --setup
~~~

Docker Compose БД остаётся запущенной после выхода run.sh: она управляется отдельно. Не выполнять down -v и не удалять существующие данные. Если уже есть рабочая локальная БД, использовать её и не повторять пример создания.

## 2. Отправить изменения в GitHub

Работать в согласованной feature-ветке. Не переключать ветку, не создавать коммит или PR без поручения, не использовать чужую Git-идентичность.

~~~bash
git branch --show-current
git status --short
git config user.name
git config user.email
git fetch origin
git diff --check
git log --oneline --left-right HEAD...origin/main
~~~

Выполнить предусмотренные AGENTS.md тесты изменённых модулей (Go, Django, доска). Добавить только нужные файлы по конкретным путям через git add --, проверить staged diff и отсутствие секретов, затем:

~~~bash
git diff --cached --check
git diff --cached --name-status
git commit -m "feat: краткое описание"
~~~

Если коммит уже создан, не повторять. Проверить имя ветки, после чего:

~~~bash
branch="$(git branch --show-current)"
if [[ -n "$branch" && "$branch" != main ]]; then
    git push -u origin "$branch"
else
    echo 'STOP: ожидалась feature-ветка' >&2
fi
~~~

Открыть PR в main: https://github.com/VIACHMEL/GO-Edtech-project/compare. После ревью и обязательных проверок — Create a merge commit. Если изменения включают другой PR, сверить его head и описать интеграцию. Не делать force push. Не отправлять базы, selected.tsv, скачанные задания, дампы, ключи, .env, данные пользователей, node_modules, .venv и сборки.

## 3. Обычный релиз: одна команда

Адрес стенда https://edtech.promodetector.top/. Только уполномоченный оператор. Ключи и пароли не отправлять в Git или чат. Обновляем только /opt/go-edtech-stage, edtech-stage-go.service и edtech-stage-django.service. Не затрагиваем другие сервисы, Caddy, PromoRadar, старый /opt/go-edtech и другие БД.

Скрипт берёт коммит из локального репозитория и передаёт его архив напрямую на VPS. Для отдельного тестового релиза допускается проверенный коммит рабочей ветки. Публикация ветки и слияние в main для такого выпуска не требуются.

### Снимок для передачи без изменения текущей ветки

GitHub и штатный `deploy.sh` принимают зафиксированный снимок с SHA. Его можно создать во временном индексе без `git commit`, переключения ветки и изменения рабочего индекса. В Git появится объект коммита, а указатель текущей ветки останется на месте.

Из корня репозитория выберите **конкретные файлы** уже проверенного комплекта. Проверьте незакоммиченные правки и новые файлы. Патч передачи в примере должен быть подготовлен относительно текущего `HEAD` и содержать только одобренные изменения:

~~~bash
release_patch=/absolute/path/edtech-release.patch
release_sha="$(
  set -euo pipefail
  release_index_dir="$(mktemp -d)"
  trap 'rm -f -- "$release_index_dir/index"; rmdir -- "$release_index_dir"' EXIT
  export GIT_INDEX_FILE="$release_index_dir/index"
  git read-tree HEAD
  git apply --cached --check "$release_patch"
  git apply --cached "$release_patch"
  git diff --cached --check
  git diff --cached --name-status >&2
  tree="$(git write-tree)"
  git commit-tree "$tree" -p HEAD -m 'Lentium: подготовленный снимок релиза'
)" && printf 'SHA релиза: %s\n' "$release_sha"
~~~

Перед отправкой просмотрите состав снимка командами `git show --stat "$release_sha"` и `git diff HEAD "$release_sha"`. Для передачи коллеге достаточно патча и базового SHA. Для публикации **отдельной** ветки используйте только обычный push после ревью:

~~~bash
git push origin "$release_sha:refs/heads/release/edtech-review"
~~~

Для согласованного тестового релиза на VPS GitHub можно пропустить. Из Git Bash на компьютере проверьте снимок и примените его с обычным подтверждением:

~~~bash
bash deploy.sh --plan --sha "$release_sha"
bash deploy.sh --sha "$release_sha"
~~~

Вторая команда предназначена для оператора после согласования схемы, окна и состава релиза. В рабочей ветке SHA снимка сохраняется только пока существует объект Git. Храните исходный проверенный патч и базовый SHA, чтобы воспроизвести его при необходимости.

### Релиз существующего коммита

В Git Bash из корня проекта:

~~~bash
git status --short --branch
release_sha="$(git rev-parse HEAD)"
git show --stat "$release_sha"
bash deploy.sh --plan --sha "$release_sha"
~~~

Без `--sha` скрипт выбирает локальный HEAD и останавливается при наличии незакоммиченных файлов. С явным SHA содержимое рабочей папки исключено из релиза. До выпуска проверьте, что в коммит вошли все нужные файлы и именно из этого состояния выполнены тесты. Файлы локального демо, тестовые аккаунты, дампы, окружение и пароли в релизный коммит не входят.

После отдельного согласования полного SHA, схемы и окна обслуживания:

~~~bash
bash deploy.sh --sha "$release_sha"
~~~

`--yes` используется только после явного согласования. `--plan` не обращается к GitHub и VPS. Для обычного выпуска через main укажите полный SHA проверенного коммита этой ветки.

Что делает deploy.sh автоматически:

1. Проверяет origin и наличие локального коммита, создаёт git archive только из этого коммита, проверяет SHA и SHA-256, передаёт архив через SCP под уникальным именем.
2. На VPS ставит flock, проверяет активные службы, их пользователя и пути, фактический DATABASE_URL, DATA_ROOT, инструменты конвертации, контрольные признаки схемы 000012/000013, текущий релиз и файлы миграций. Обычный режим останавливается при расхождении каталогов миграций. Для проверенной базы версии 19, 24, 25 или 32–40 есть отдельный режим ниже.
3. Собирает Go и импортёр, доску и Django в отдельном releases/<SHA>; текущий сайт продолжает работать. Выполняет Django check/collectstatic и проверку прав Caddy.
4. Останавливает только Lentium, сохраняет PostgreSQL, app.env, uploads и task-data в root-only каталог /var/backups/edtech-stage/release-*. Проверяет чтение дампа и архивов; это ещё не тест восстановления.
5. Переключает ссылки на новую сборку и запускает обе службы; проверяет HTTPS /health, /login/, SHA-256 отдаваемого JS доски и путь реально запущенного Go-процесса. Проверяет Caddy и PostgreSQL.
6. Печатает PASS с SHA и путём резервной копии. Старые релизы, архивы и резервные копии на VPS не удаляет. Временный архив на компьютере удаляет только из собственной временной директории.

Сеансы Go хранятся в памяти: после переключения нужен повторный вход. Сборка занимает время, но сайт до backup остаётся доступен. Отсутствие ручных шагов не означает мгновенную сборку.

После PASS проверить браузером изменённые функции и основной сценарий преподаватель → конструктор → выдача → ученик → ответ → сдача; доску, изображения и вложения. Проверить другие приложения отдельно, не перезапускать их. PASS не доказывает полный E2E.

**Ограничения:** быстрый путь рассчитан на уже завершённый первый выпуск PR #25: обе стабильные ссылки должны вести в один releases/<SHA>, миграции 12/13 должны быть применены, DATA_ROOT настроен постоянным Environment= в Go-службе. При несоответствии он остановится. Не считать эту инструкцию доказательством, что первый релиз уже выполнен. Диск и объём накопленных backup контролировать отдельно; автоматической очистки нет.

### PPTX и превью документов на VPS

На Debian/Ubuntu проверьте наличие LibreOffice Impress для слайдов, Writer для DOCX и Poppler для PDF. Если пакетов нет, установите их в согласованное окно:

~~~bash
sudo apt-get update
sudo apt-get install -y libreoffice-impress libreoffice-writer poppler-utils
sudo -u edtechstage /usr/bin/soffice --version
sudo -u edtechstage /usr/bin/pdftoppm -v
~~~

Если инструменты установлены в другом каталоге, укажите абсолютные пути в `PPTX_SOFFICE` и `PPTX_PDFTOPPM` в `/etc/edtech-stage/app.env`. Новый процесс Go читает это окружение при запуске. После выпуска приложите тестовый PPTX в уроке преподавателя, проверьте открытие слайдов учеником и скачивание оригинала. Если сервер отвечает 503, смотрите, какой инструмент не найден, через `journalctl -u edtech-stage-go.service -n 50 --no-pager`.

## 4. Обновление схемы до 41

Устная оценка последней миграции помогает выбрать, что искать, но не определяет состояние базы. Go читает схему при рабочих запросах. Номер запущенного релиза и набор SQL-файлов на диске сами по себе не подтверждают, какие изменения выполнились.

### Инвентаризация для оператора

В согласованной SSH-сессии можно снять структуру БД без строк таблиц. Выполняйте от root на VPS с Lentium:

~~~bash
set -euo pipefail
umask 077
inventory="$(mktemp -d /tmp/edtech-schema-XXXXXXXX)"
runuser -u postgres -- pg_dump --schema-only --schema=public --no-owner --no-acl edtech_stage_db |
  sed '/^\\restrict /d; /^\\unrestrict /d' > "$inventory/public.sql"
sha256sum "$inventory/public.sql"
runuser -u postgres -- psql -X -d edtech_stage_db -c "
SELECT to_regclass('public.google_calendar_connections') AS v24,
       to_regclass('public.crm_entries') AS v25,
       to_regclass('public.task_import_runs') AS v26,
       (SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='users' AND column_name IN ('avatar','avatar_image')) AS avatar_columns,
       to_regclass('public.login_sessions') AS sessions_41,
       EXISTS(SELECT FROM information_schema.columns WHERE table_schema='public' AND table_name='task_versions' AND column_name='search_text') AS search_41;"
~~~

Сверьте `public.sql` со схемой тестовой базы, созданной из каталогов этого SHA до подтверждённой версии 19, 24, 25 или 32–40 включительно, по возможности тем же клиентом PostgreSQL. Отдельно проверьте владельцев и права `edtech_stage_app` и отсутствие миграций из другой ветки. Названия таблиц в запросе помогают найти кандидата, но не заменяют сравнение колонок, индексов и ограничений. На копии реальной базы примените хвост, поднимите Go с Django и пройдите приёмку. Если версия, схема или права отличаются, остановитесь на инвентаризации и согласуйте отдельную цепочку. Схему и дамп базы не добавляйте в Git.

| Подтверждённая исходная схема | Хвост |
| --- | --- |
| 19 | 20–41 |
| 24 | 25–41 |
| 25 | 26–41 |
| 32 | 33–41 |
| 33 | 34–41 |
| 34 | 35–41 |
| 35 | 36–41 |
| 36 | 37–41 |
| 37 | 38–41 |
| 38 | 39–41 |
| 39 | 40–41 |
| 40 | 41 |

Миграция 41 добавляет `login_sessions` и вычисляемую колонку `task_versions.search_text`. Колонка требует перезаписи таблицы. Проверьте свободное место и окно остановки. После первого перехода с прежней версии пользователи входят заново. Дальнейшие перезапуски сохраняют вход до истечения сессии. `/health` проверяет доступность БД и новых полей. Обновление каталога выполняется [отдельно](kompege-catalog.md).

Миграция 40 добавляет в users номер аватарки и обработанное изображение. Для существующих аккаунтов сохраняются инициалы. Перед запуском нового Go проверьте наличие обеих колонок avatar и avatar_image.

20 добавляет состояние запуска урока и связь назначений с уроком, 21 фиксирует напоминания, 22 добавляет презентации на доске, 23 создаёт учебный журнал, 24 добавляет Google Calendar. 25 добавляет CRM, 26 журналирует импорт, 27 уточняет уникальность заданий групповых уроков, 28 добавляет учебную нагрузку, 29 позволяет скрывать удалённые варианты, 30 расширяет журнал и добавляет обложки, 31 добавляет детали расходов и бюджет, 32 добавляет дату удаления аккаунта.

### Запуск после проверки

После сверки запишите номер исходной миграции и SHA-256 именно с проверенной базы. Локально в Git Bash:

~~~bash
read -rp 'Подтверждённая исходная миграция (19, 24, 25 или 32–40): ' schema_from
read -rp 'SHA-256 проверенной схемы: ' schema_sha
release_sha="$(git rev-parse HEAD)"
bash deploy.sh --plan --sha "$release_sha" --migrate-from "$schema_from" --schema-sha256 "$schema_sha"
bash deploy.sh --sha "$release_sha" --migrate-from "$schema_from" --schema-sha256 "$schema_sha"
~~~

Первая команда проверяет каталог коммита и печатает цепочку без сети. Вторая требует отдельного подтверждения выпуска. Скрипт проверяет отпечаток схемы перед сборкой и перед резервным копированием. После остановки Lentium и проверенной копии применяет SQL и права на новые таблицы одной транзакцией с `ON_ERROR_STOP`. В резервной папке остаются отпечатки схемы до и после и список выбранных файлов. Затем переключает Go и Django вместе. Банк и конфигурация служб в этом режиме не меняются.

Если произошёл сбой в фазе `migration`, до запуска служб посмотрите состояние транзакции и фактическую схему. После успешного SQL и сбоя новой сборки проверьте совместимость прежней сборки с уже применённой схемой. Down-миграции и восстановление дампа применяются только по согласованному плану с проверкой на отдельной БД.

Для первого выпуска 270 заданий и 158 материалов — [раздел релиза банка](deployment-vps.md#релиз-банка-егэ-по-информатике). Он исторически описывает два PR; PR #25 уже содержит интегрированную ветку доски из PR #24. Не выполнять отдельный merge #24 повторно. selected.tsv передаётся через SCP отдельно, импортёр запускается через systemd-run с EnvironmentFile=/etc/edtech-stage/app.env и DATA_ROOT=/var/lib/edtech-stage/task-data. Сохранять source_ref целиком, включая :20/:21; сверять версии, квоты и контрольные суммы материалов. Не обходить ограничения источника 403/429.

При STOP из-за миграций новый releases/<SHA> уже может быть распакован. Не удалять и не перезаписывать его автоматически: использовать при согласованном ручном выпуске после проверки SHA и состояния. Не перезапускать скрипт вслепую.

## 5. Диагностика и ручной откат

При ошибке скрипт выводит phase, SHA, backup и archive. Если сбой произошёл до переключения ссылок в фазе backup, он пытается вернуть прежние службы. При проблеме после переключения требуется проверка состояния; автоматический откат не выполняется, чтобы не запускать неподходящий код поверх новых данных.

При обрыве SSH обычная сборка/выкладка может прерваться. Подключиться отдельно:

~~~bash
ssh "root@${EDTECH_VPS_HOST:-edtech.promodetector.top}"
~~~

~~~bash
systemctl status edtech-stage-go edtech-stage-django --no-pager
journalctl -u edtech-stage-go -u edtech-stage-django -n 80 --no-pager
readlink -f /opt/go-edtech-stage/frontend
readlink -f /opt/go-edtech-stage/bin/edtech-server
ls -dt /var/backups/edtech-stage/release-* 2>/dev/null | head
flock -n /run/lock/edtech-stage-deploy.lock true && echo 'Lock свободен'
curl -fsS https://edtech.promodetector.top/health
~~~

До принятия решения проверить, нет ли продолжающейся операции. Не удалять файлы, не запускать повторно миграции, не выполнять DROP DATABASE. Не выводить содержимое app.env.

Ручной откат обычного **совместимого** релиза: в backup/previous-paths.txt записаны прежние абсолютные пути. Следующий блок предназначен только для случая, когда текущая схема и записанные новой версией данные совместимы со старым кодом. При миграциях использовать отдельный план; он не восстанавливает БД и файлы из дампа.

~~~bash
(
    set -euo pipefail
    cd /tmp
    exec 9>/run/lock/edtech-stage-deploy.lock
    flock -n 9
    read -rp 'Путь backup неудачного релиза: ' backup
    [[ "$backup" == /var/backups/edtech-stage/release-* ]]
    test -s "$backup/db.dump"
    mapfile -t previous < "$backup/previous-paths.txt"
    [[ "${#previous[@]}" == 2 ]]
    app=/opt/go-edtech-stage
    old_front="${previous[0]}"; old_bin="${previous[1]}"
    old_release="$(dirname "$(dirname "$old_bin")")"
    [[ "$old_release" == "$app/releases/"* && "$(basename "$old_release")" =~ ^[0-9a-f]{40}$ ]]
    [[ "$old_front" == "$old_release/frontend" && "$old_bin" == "$old_release/bin/edtech-server" ]]
    test -d "$old_front"; test -x "$old_bin"
    test -L "$app/frontend"; test -L "$app/bin/edtech-server"
    read -rp 'Совместимость схемы и данных подтверждена? Введите YES: ' ok
    [[ "$ok" == YES ]]
    systemctl stop edtech-stage-go edtech-stage-django
    ln -sT "$old_front" "$app/frontend.rollback-$$"
    mv -Tf "$app/frontend.rollback-$$" "$app/frontend"
    ln -sT "$old_bin" "$app/bin/edtech-server.rollback-$$"
    mv -Tf "$app/bin/edtech-server.rollback-$$" "$app/bin/edtech-server"
    systemctl start edtech-stage-django edtech-stage-go
    systemctl is-active edtech-stage-django edtech-stage-go
    curl --retry 5 --retry-all-errors --retry-delay 2 --max-time 10 -fsS https://edtech.promodetector.top/health
)
~~~

Не восстанавливать дамп и не делать down-миграцию без отдельного разрешения. Резервные копии с секретами остаются root-only; тест восстановления и внешнее резервирование выполняются отдельно.

## 6. Инструкция для ИИ и результаты проверки

Прочитать AGENTS.md и этот файл. Проверить ветку, diff, локальные тесты, подготовить PR; после согласованного merge использовать bash deploy.sh --plan и bash deploy.sh либо утверждённый SHA. Не переключать локальные ветки без разрешения, не менять чужие сервисы, не удалять файлы. При обычном выпуске не повторять десятки ручных операций; продолжать до целостного результата, останавливать опасные действия при реальном блокере.

В отчёте указать PR, утверждённый и реально запущенный SHA, тесты, состояние служб, HTTPS/статики, путь backup и ручные проверки. Не считать Git push или локальный PASS доказательством выкладки.

`bash -n` проверяет синтаксис скрипта. Офлайн-проверка `deploy.sh --plan` подтверждает, что локальный SHA существует и подходит для подготовки архива. Проверка Windows Git Bash может подтвердить локальный вход, CRM и доску на демо-БД. Приёмка удалённой версии проводится отдельно после выпуска, включая проверку версии служб и сценариев по HTTPS.
