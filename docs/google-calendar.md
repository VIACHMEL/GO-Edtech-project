# Google Календарь

Преподаватель открывает **Календарь → Google Календарь** и подключает основной календарь своего Google-аккаунта. Локальное расписание остаётся источником данных. Экспорт передаёт название, начало и окончание занятия. Lentium не добавляет участников и не передаёт их контакты, условия заданий и ответы.

На странице интеграции можно выбрать дату, увидеть свободные интервалы с 09:00 до 21:00 по выбранному часовому поясу преподавателя (с учётом перехода на летнее и зимнее время) по данным Lentium и Google и экспортировать выбранные занятия. При создании и переносе занятия Go учитывает пересечение с занятыми интервалами основного календаря. Для переноса связь с исходным событием исключает его из проверки. Если Google недоступен, подключённый календарь показывает ошибку вместо предположения о свободном времени.

После первого экспорта перенос обновляет то же событие Google. Если Google не подтвердил обновление, локальное изменение сохраняется и отображается действие повторной синхронизации. Повторный экспорт использует тот же идентификатор события. Отключение удаляет сохранённый доступ Lentium и оставляет экспортированные события в Google. Чтобы отозвать разрешение приложения у Google, используйте [настройки доступа аккаунта](https://myaccount.google.com/connections).

## Настройка

1. Создайте проект в Google Cloud, включите Google Calendar API, настройте экран согласия и добавьте тестовые аккаунты. Создайте OAuth-клиент типа Web application. [Подготовка Google Workspace](https://developers.google.com/workspace/guides/get-started) · [Серверный поток OAuth](https://developers.google.com/identity/protocols/oauth2/web-server)
2. Укажите точный URI возврата `/teacher/calendar/google/callback/` с адресом браузера. Например, `http://127.0.0.1:8080/teacher/calendar/google/callback/` для локального теста или адрес согласованного HTTPS-стенда. URI в конфигурации Go и в Google Cloud должен совпадать, включая порт и завершающий `/`.
3. Сгенерируйте ключ на установку командой `openssl rand -base64 32`. Задайте перечисленные переменные в защищённом окружении процесса Go. Храните ключ отдельно от БД и сохраняйте его при обновлениях. Он защищает refresh-токены и участвует в создании устойчивых идентификаторов событий. Смена ключа требует отдельного плана.

```dotenv
GOOGLE_CALENDAR_CLIENT_ID=
GOOGLE_CALENDAR_CLIENT_SECRET=
GOOGLE_CALENDAR_REDIRECT_URL=http://127.0.0.1:8080/teacher/calendar/google/callback/
GOOGLE_CALENDAR_ENCRYPTION_KEY=
```

4. Для существующей отдельной локальной БД проверьте наличие `000024_google_calendar` и примените только ещё не применённую миграцию. При локальном запуске `bash run.sh` читает эти четыре ключа из корневого `.env`; уже экспортированные значения имеют приоритет. На VPS используется **не** `.env` репозитория, а `EnvironmentFile` службы Go. На VPS используйте отдельное согласование миграции по [регламенту](quick-vps-release.md).
5. Под тестовым преподавателем подключите Google, проверьте, что личное событие закрывает выбранный интервал, экспортируйте занятие, перенесите его и убедитесь, что в Google изменилось то же событие. Проверьте другой аккаунт преподавателя и ученика. Для тестового приложения Google может ограничивать срок жизни refresh-токена. При отзыве доступа отключите и подключите календарь заново. [Сроки OAuth-токенов](https://developers.google.com/identity/protocols/oauth2#expiration)

Используется разрешение `calendar.events.owned`. Go читает только поля, нужные для расчёта занятости, включая интервалы повторяющихся и событий на весь день. При переносе события нужен его собственный идентификатор, поэтому используются интервалы `events.list`. [Разрешения Calendar API](https://developers.google.com/workspace/calendar/api/auth) · [Список событий](https://developers.google.com/workspace/calendar/api/v3/reference/events/list)

Без настроек Google действующий локальный календарь и сохранение занятий работают самостоятельно. Автоматический импорт событий Google, расписание из дополнительных календарей и синхронизация редактирования из Google в Lentium не входят в этот этап.

## Если ключи добавлены, но подключение не работает

1. **Нет кнопки «Подключить Google».** Для данного VPS Go должен читать
   `/etc/edtech-stage/app.env`. Проверьте путь без просмотра значений:
   `systemctl show -p EnvironmentFiles edtech-stage-go.service`.
   Уже запущенный процесс не подхватит изменение файла: в согласованное окно
   перезапустите только Go (`sudo systemctl restart edtech-stage-go.service`).
   Текущие сеансы могут потребовать повторного входа. На новой версии
   `sudo journalctl -u edtech-stage-go.service -b --grep='google-calendar:' -n 3 --no-pager`
   покажет, принял ли Go конфигурацию, либо названия неверных полей без их значений.
   Не присылайте файл, вывод `env` или URL возврата с параметрами `code` и `state`.
   Ключ шифрования меняют **не** для обычного перезапуска: старые подключения
   зашифрованы предыдущим ключом.
2. **Кнопка есть, но отказывает Google.** В том же проекте Cloud включите
   [Calendar API](https://console.cloud.google.com/apis/library/calendar-json.googleapis.com).
   В Web-клиенте в **Authorized redirect URIs** и в окружении Go должен стоять
   одинаковый URI: `https://edtech.promodetector.top/teacher/calendar/google/callback/`
   для этого стенда. Для External / Testing добавьте аккаунт преподавателя в
   **Test users**. В режиме Testing для этого scope срок refresh-токена обычно
   семь дней; при сообщении об отзыве доступа преподаватель переподключает
   календарь. [URI и согласие](https://developers.google.com/identity/protocols/oauth2/web-server)
   · [Сроки токенов](https://developers.google.com/identity/protocols/oauth2#expiration).
3. **Вместо страницы ошибка сервера до перехода в Google.** Сверьте миграцию
   000024 и права прикладной роли: должны существовать
   `google_calendar_oauth`, `google_calendar_connections`, `google_calendar_exports`
   с SELECT, INSERT, UPDATE, DELETE для `edtech_stage_app`. Не запускайте
   существующие миграции повторно. Без чтения записей проверка на этом VPS:

   ```bash
   sudo -u postgres psql -X -d edtech_stage_db -c "
   SELECT tab, to_regclass('public.' || tab) IS NOT NULL AS present,
          NOT EXISTS (SELECT FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p
                      WHERE has_table_privilege('edtech_stage_app', to_regclass('public.' || tab), p) IS NOT TRUE) AS grants_ok
   FROM unnest(ARRAY['google_calendar_oauth','google_calendar_connections','google_calendar_exports']) tab;"
   ```

4. **Урок сохранён, но в Google его нет.** Подключение не выгружает всё расписание.
   Выберите дату, экспортируйте нужное занятие, затем перенесите его в Lentium.
   На аккаунте преподавателя должно остаться ровно одно событие с новым временем.
   Ошибка обмена не означает, что Google ничего не записал: повторите экспорт
   того же занятия (идентификатор не меняется), не создавайте дубликат вручную.
