# gRPC Chat

Учебный личный мессенджер на Go: модульный монолит с gRPC, PostgreSQL,
GORM, JWT и server streaming.

## Запуск мессенджера

```sh
cp .env.example .env
# Замените JWT_SECRET и пароль PostgreSQL, затем:
docker compose --env-file .env up --build
```

<<<<<<< HEAD
После запуска откройте **<http://localhost:3000>**. Зарегистрируйтесь, нажмите
«Новый чат» и найдите собеседника по имени пользователя. Для проверки переписки
между двумя аккаунтами используйте два профиля браузера или обычное и приватное
окна.

При разработке фронтенда запустите Go-сервер с зависимостями через
`docker compose --env-file .env up --build server`, затем выполните
`npm ci` и `npm run dev` в каталоге `frontend`. Требуется Node.js 22.18 или новее.
`CHAT_API_ORIGIN` в `frontend/.env.local` задаёт адрес серверного API.
При работе через обратный прокси, который меняет хост или протокол, задайте
публичный адрес приложения через `CHAT_APP_ORIGIN`.

Проверки фронтенда в `frontend`: `npm run lint`, `npm run typecheck`,
`npm test` и `npm run build`.
`npm run test:integration` проверяет HTTP и SSE через запущенный Next.js.
Он создаёт три тестовых аккаунта, поэтому запускайте его с отдельной тестовой
базой. Другой адрес фронтенда можно задать через `CHAT_TEST_ORIGIN`.

## Web API Console

Консоль доступна на **<http://localhost:8080/docs>**. Это встроенная
интерактивная документация: в ней можно зарегистрироваться, войти, автоматически
подставить JWT, вызвать профильные RPC, изменить статус и смотреть Event stream.

Миграции применяются отдельным контейнером до старта gRPC-сервера на `:50051`;
web UI и JSON/SSE facade слушают `:8080`.
=======
Миграции применяются отдельным контейнером до старта gRPC-сервера на `:50051`.
Веб-интерфейс доступен на http://127.0.0.1:3000. Next.js вызывает gRPC-сервисы Go
и передаёт поток `EventService.SubscribeEvents` в браузер через SSE.

>>>>>>> origin/feature/message-and-event
`Register` и `Login` публичны; остальные RPC требуют metadata
`authorization: Bearer <JWT>`.

Для локальной разработки с уже запущенным Go-сервером запустите
`npm ci` и `npm run dev` в каталоге `frontend`. По умолчанию адаптер
подключается к `127.0.0.1:50051`, адрес можно задать через `CHAT_GRPC_TARGET`.

`GetUser` принимает UUID, `FindUser` выполняет точный поиск username без учёта
регистра. `FindByUsername` оставлен как совместимый alias. Статусы `ONLINE`,
`IDLE`, `DND` сохраняются как пользовательская настройка, а `OFFLINE`
вычисляется автоматически при отсутствии активного `SubscribeEvents`.

<<<<<<< HEAD
Полная документация по gRPC, HTTP-маршрутам, curl/grpcurl, JWT, статусам,
событиям и переменным окружения: [docs/API.md](docs/API.md).
=======
Браузер отмечает видимые входящие сообщения через `ReadReceiptService.MarkRead`
с массивом `message_ids`. Клиенты могут передать `up_to_message_id` для
подтверждения входящих сообщений до указанного включительно.
>>>>>>> origin/feature/message-and-event
