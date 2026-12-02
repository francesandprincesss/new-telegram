# gRPC Chat

Учебный личный мессенджер на Go: модульный монолит с gRPC, PostgreSQL,
GORM, JWT и server streaming.

## Запуск

```sh
cp .env.example .env
# Замените JWT_SECRET и пароль PostgreSQL, затем:
docker compose --env-file .env up --build
```

Миграции применяются отдельным контейнером до старта gRPC-сервера на `:50051`.
Веб-интерфейс доступен на http://127.0.0.1:3000. Next.js вызывает gRPC-сервисы Go
и передаёт поток `EventService.SubscribeEvents` в браузер через SSE.

`Register` и `Login` публичны; остальные RPC требуют metadata
`authorization: Bearer <JWT>`.

Для локальной разработки с уже запущенным Go-сервером запустите
`npm ci` и `npm run dev` в каталоге `frontend`. По умолчанию адаптер
подключается к `127.0.0.1:50051`, адрес можно задать через `CHAT_GRPC_TARGET`.

`GetUser` принимает UUID, `FindUser` выполняет точный поиск username без учёта
регистра. `FindByUsername` оставлен как совместимый alias. Статусы `ONLINE`,
`IDLE`, `DND` сохраняются как пользовательская настройка, а `OFFLINE`
вычисляется автоматически при отсутствии активного `SubscribeEvents`.

Браузер отмечает видимые входящие сообщения через `ReadReceiptService.MarkRead`
с массивом `message_ids`. Клиенты могут передать `up_to_message_id` для
подтверждения входящих сообщений до указанного включительно.
