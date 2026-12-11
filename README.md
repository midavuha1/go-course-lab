# trip-service

Сервис поездок. Умеет создавать поездку, отдавать её по id, завершать, принимать
координаты и отдавать маршрут. Одни и те же операции доступны по HTTP и gRPC. В фоне
сервис опрашивает поездки без свежих координат через Push Service, публикует событие
о завершении поездки в Kafka и создаёт поездки по командам из Kafka.

HTTP на chi, gRPC на protobuf, PostgreSQL через pgx, Kafka через franz-go, телеметрия
через OpenTelemetry.

В лабораторной работе 2 код разложен по слоям, добавлены тесты, линтер, структурные
логи, трейсы и метрики. В лабораторной работе 3 добавлены координаты и пул воркеров.
В лабораторной работе 4 добавлены gRPC, gRPC-клиент пушей, producer, consumer, DLQ и
идемпотентная обработка команд.

## Что понадобится

- Go 1.27 или новее;
- Docker и `tripgoctl` для локального окружения (на Windows — через WSL2);
- `make`, `golangci-lint` v2;
- `protoc` для повторной генерации protobuf-кода;
- `grpcurl` для ручной проверки gRPC, `rpk` для чтения топиков.

Плагины `protoc-gen-go` и `protoc-gen-go-grpc` являются tool-зависимостями модуля.
`make generate` сам собирает их в `$HOME/.local/protobin`. По умолчанию используется
`$HOME/.local/protoc/bin/protoc`; другой бинарь можно передать через
`make generate PROTOC=/path/to/protoc`.

## Как запустить

```bash
tripgoctl cluster start        # один раз на машине
tripgoctl environment start    # PostgreSQL, телеметрия, Push Service, Redpanda; создаёт .env
tripgoctl connect              # адреса базы, Jaeger, Grafana, Prometheus и Redpanda Console
make migrate                   # накатывает миграции
make run                       # запускает HTTP на :8080 и gRPC на :9091
```

Если порт 8080 занят: `make run HTTP_ADDR=:8081`. При старте сервис проверяет соединение
с базой и не запускается, если она недоступна.

| Команда | Что делает |
|---|---|
| `make generate` | кодоген из OpenAPI и обоих proto, сборка protoc-плагинов, генерация моков |
| `make lint` | golangci-lint с конфигом курса |
| `make test` | unit-тесты с `-race`, в конце печатает покрытие domain + usecase |
| `make test-integration` | тесты PostgreSQL и реального Redpanda с тегом `integration`, два прогона |

Интеграционный тест consumer'а создаёт отдельные временные топики и отдельную
consumer-группу, а после проверки удаляет их. Основные топики, данные и оффсеты группы
`trip-service` он не использует.

## Переменные окружения

Примеры — в `.env.example`, рабочие значения — в `.env`, который создаёт `tripgoctl`.

| Переменная | Пример | Зачем |
|---|---|---|
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |
| `GRPC_ADDR` | `:9091` | адрес gRPC-сервера |
| `LOG_LEVEL` | `info` | уровень логов, по умолчанию `info` |
| `SHUTDOWN_TIMEOUT` | `10s` | общий таймаут graceful shutdown |
| `DATABASE_URL` | из `tripgoctl` | подключение к PostgreSQL |
| `DATABASE_MAX_CONNS` | `10` | максимальный размер пула |
| `DATABASE_MIN_CONNS` | `2` | минимальный размер пула |
| `DATABASE_MAX_CONN_LIFETIME` | `30m` | сколько живёт соединение |
| `DATABASE_CONNECT_TIMEOUT` | `5s` | таймаут подключения и проверки при старте |
| `DATABASE_QUERY_TIMEOUT` | `3s` | таймаут каждого запроса к базе |
| `OTEL_SERVICE_NAME` | `trip-service` | имя сервиса в телеметрии |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | из `tripgoctl` | адрес коллектора |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | протокол отправки |
| `OTEL_TRACES_SAMPLER` | `parentbased_always_on` | какие трейсы записывать |
| `OTEL_RESOURCE_ATTRIBUTES` | `service.namespace=tripgo,deployment.environment=local` | атрибуты сервиса |
| `POSITION_CHECK_INTERVAL` | `30s` | период сканера устаревших поездок |
| `POSITION_STALE_AFTER` | `60s` | сколько без координат поездка считается устаревшей |
| `POSITION_WORKERS` | `4` | сколько воркеров разбирают очередь опроса |
| `POSITION_QUEUE_SIZE` | `100` | ёмкость очереди опроса |
| `PUSH_TRANSPORT` | `grpc` | реализация гейтвея: `grpc` по умолчанию или `http` |
| `PUSH_GRPC_ADDR` | из `tripgoctl` | адрес gRPC Push Service |
| `PUSH_HTTP_URL` | из `tripgoctl` | адрес HTTP Push Service для режима `http` |
| `PUSH_REQUEST_TIMEOUT` | `1s` | таймаут одного запроса в Push Service |
| `BROKER_BROKERS` | из `tripgoctl` | адреса брокеров Kafka через запятую |
| `TRIP_EVENTS_TOPIC` | `trip.events.v1` | топик событий о завершении |
| `TRIP_COMMANDS_TOPIC` | `trip.commands.v1` | топик команд создания поездки |
| `TRIP_COMMANDS_DLQ_TOPIC` | `trip.commands.v1.dlq` | DLQ необработанных команд |
| `CONSUMER_GROUP` | `trip-service` | consumer-группа команд |

Топики и `CONSUMER_GROUP` имеют значения по умолчанию. Остальные адреса и настройки
подключений нужно взять из `.env` или `.env.example`.

## HTTP API

| Метод и путь | Что делает |
|---|---|
| `POST /api/v1/trips` | создаёт поездку, отвечает `201` и заголовком `Location` |
| `GET /api/v1/trips/{tripId}` | отдаёт поездку, `200` |
| `POST /api/v1/trips/{tripId}/finish` | завершает поездку, `200` |
| `POST /api/v1/trips/{tripId}/positions` | сохраняет координату поездки, `201` |
| `GET /api/v1/trips/{tripId}/positions` | отдаёт маршрут по времени записи, `200` |
| `GET /health` | `200`, в базу не ходит |
| `GET /ready` | `200`, или `503`, если база недоступна |

Ошибки приходят как `application/problem+json` с полем `code`: `invalid_request` (400),
`trip_not_found` (404), `driver_busy` и `trip_completed` (409), `internal_error` (500,
без деталей внутренней ошибки). Типы и роутер сгенерированы из
`contracts/openapi/trip-service.openapi.yaml`.

## gRPC API

Контракт: `contracts/proto/trip/v1/trip_service.proto`. Сгенерированный сервер и клиент
закоммичены в `internal/generated`. Сервис слушает `GRPC_ADDR`, включены reflection и
стандартный `grpc.health.v1.Health`.

| Метод | Назначение |
|---|---|
| `tripgo.trip.v1.TripService/CreateTrip` | создать поездку |
| `tripgo.trip.v1.TripService/GetTrip` | получить поездку по `trip_id` |
| `tripgo.trip.v1.TripService/FinishTrip` | завершить поездку |
| `tripgo.trip.v1.TripService/AddPosition` | добавить координату |
| `tripgo.trip.v1.TripService/ListPositions` | получить маршрут |

Поля `from`, `to`, `limit` есть в исходном контракте `ListPositionsRequest`, но фильтрация
в этой работе не задана: как и HTTP-ручка, gRPC-метод возвращает весь маршрут.

HTTP и gRPC вызывают одни экземпляры usecase. В `internal/grpc/trip/convert` находится
преобразование protobuf ↔ домен, в `internal/grpc/trip/grpcerr` — единый маппинг ошибок.
Protobuf-типы в домен и usecase не передаются.

| Ошибка | gRPC | HTTP |
|---|---|---|
| валидация | `INVALID_ARGUMENT` | 400 |
| `ErrTripNotFound` | `NOT_FOUND` | 404 |
| `ErrTripCompleted` | `FAILED_PRECONDITION` | 409 |
| `ErrDriverBusy` | `ALREADY_EXISTS` | 409 |
| отмена контекста | `CANCELED` | — |
| истёк deadline | `DEADLINE_EXCEEDED` | — |
| прочее | `INTERNAL` с текстом `internal error` | 500 |

Unary-interceptor'ы: логирование и recover; трейсы и стандартные gRPC-метрики добавляет
`otelgrpc`. Остановка — `GracefulStop` в общем shutdown вместе с HTTP и consumer'ом.

Проверка reflection и одной ручки:

```bash
grpcurl -plaintext localhost:9091 list
grpcurl -plaintext -d '{"trip_id":"'$TRIP_ID'"}' \
  localhost:9091 tripgo.trip.v1.TripService/GetTrip
```

## Kafka: события и команды

Оба рабочих топика используют JSON. Схемы и примеры лежат в `contracts/events/README.md`.

| Параметр | `trip.events.v1` | `trip.commands.v1` |
|---|---|---|
| Сообщение | `TripCompletedEvent` | `CreateTripCommand` |
| Кто пишет | trip-service | вручную через Redpanda Console |
| Кто читает | внешние сервисы | trip-service, группа `trip-service` |
| Ключ | `trip_id` | `driver_id` |
| Заголовки | `event_type`, `event_id`, `content-type` | `content-type` |
| DLQ | — | `trip.commands.v1.dlq` |

Ключ команды `driver_id` сохраняет порядок команд одного водителя внутри партиции.
Ключ события `trip_id` группирует события одной поездки.

### Producer

После успешного коммита завершения поездки `finish` вызывает
`EventsProducer.PublishTripCompleted`. Producer формирует новый UUID `event_id`, JSON по
контракту, ключ `trip_id` и заголовки `event_type: trip.completed`,
`event_id` и `content-type: application/json`. Значение `event_id` в теле и заголовке
совпадает. Публикация синхронно подтверждается брокером.

Ошибка публикации пишется в лог уровнем Error и учитывается метрикой, но не откатывает
поездку: HTTP/gRPC-клиент получает успешный finish.

**Где может потеряться событие.** Поездка уже закоммичена в PostgreSQL, а событие ещё не
подтверждено Kafka: например, процесс упал сразу после коммита или брокер вернул ошибку.
В этом окне в БД есть `completed`, а в `trip.events.v1` события может не быть. Это
сознательное упрощение лабораторной 4; transactional outbox в лабораторной 5 закрывает
его одной атомарной записью изменения и события.

### Consumer и идемпотентность

`trip.commands.v1` читается группой `trip-service` с выключенным автокоммитом.
Партиции одного fetch обрабатываются независимо, записи внутри партиции — последовательно.
Оффсет коммитится вручную после обработки сообщения, поэтому гарантия — at-least-once.

Для каждой валидной команды `createcommand` в одной транзакции:

1. проверяет `command_id` в `processed_commands`;
2. создаёт поездку и запись истории статусов;
3. вставляет `command_id` и `trip_id` в `processed_commands`.

Если команда уже есть, это повтор: новая поездка не создаётся, оффсет коммитится, метрика
получает `result=duplicate`. Если конкурирующий экземпляр вставил тот же `command_id`,
`ON CONFLICT DO NOTHING` возвращает «не вставлено», транзакция откатывается, а сообщение
тоже считается повтором, а не ошибкой.

Если `command_id` новый, но водитель занят, это конфликт, а не повтор: сообщение идёт в DLQ.

При остановке consumer прекращает получать новые fetch, дорабатывает уже взятые записи,
после чего закрывается клиент. Новые запросы HTTP/gRPC в это время уже остановлены.

### DLQ и ошибки обработки

| Ситуация | Результат |
|---|---|
| валидная новая команда | поездка создана, `result=ok`, оффсет закоммичен |
| повторный `command_id` | поездка не создана, `result=duplicate`, оффсет закоммичен |
| невалидный JSON | DLQ с `dlq.reason=invalid_json` |
| ошибка валидации | DLQ с `dlq.reason=validation` |
| водитель занят | DLQ с `dlq.reason=driver_busy` |
| прочая ошибка | DLQ с `dlq.reason=internal` |

В DLQ копируются исходные key, value и заголовки. Добавляются `dlq.reason`, `dlq.error`,
`dlq.original_topic`, `dlq.original_partition`, `dlq.original_offset`, `dlq.occurred_at`.
Отправка в DLQ логируется уровнем Error. После этого оффсет исходного сообщения
коммитится, поэтому битая запись не останавливает партицию.

Ретраев в этой работе нет. Даже временная ошибка БД отправляет валидную команду в DLQ,
хотя со второй попытки она могла бы пройти. Это упрощение задания; backoff появляется в
следующей работе. Сообщения из DLQ нужно разобрать, исправить причину и затем повторно
отправить с новым `command_id`, если требуется новая попытка бизнес-операции.

### Метрики Kafka и push

- `tripgo.events.published{result="ok|error"}` — результат публикации события;
- `tripgo.commands.consumed{result="ok|duplicate|dlq"}` — результат обработки команды;
- `tripgo.consumer.lag{topic,partition}` — lag по high watermark;
- `tripgo.push.grpc.requests{code="OK|UNAVAILABLE|DEADLINE_EXCEEDED|RESOURCE_EXHAUSTED|..."}` —
  gRPC-код каждого ответа Push Service.

## Архитектура

| Слой | Что делает |
|---|---|
| `internal/domain/trip` | поездка, координата и их правила, статусы и доменные ошибки |
| `internal/model` | структуры данных между слоями |
| `internal/usecase/trip/...` | сценарии, транзакции, метрики и вызовы портов |
| `internal/http/...` | HTTP-транспорт и problem+json |
| `internal/grpc/...` | gRPC-транспорт, конвертация и маппинг кодов |
| `internal/consumer/tripcommands` | consumer, обработчик команд и DLQ |
| `internal/infra/kafka` | producer событий и метрики Kafka |
| `internal/repository/trip` | SQL-запросы к PostgreSQL, включая inbox |
| `internal/gateway/pushgrpc` | постоянный gRPC-клиент Push Service |
| `internal/gateway/push` | необязательный HTTP-клиент Push Service |
| `internal/worker/positions` | сканер устаревших поездок, очередь и пул воркеров |
| `internal/infra` | подключения, транзакции, логгер и телеметрия |
| `internal/container` | создаёт объекты и связывает их между собой |
| `cmd/trip-service` | запускает HTTP и gRPC, выполняет общий shutdown |

Интерфейсы объявлены там, где ими пользуются. Репозиторий, producer и Push Service можно
заменить без изменения домена. Правила слоёв дополнительно проверяет depguard в линтере.

## Опрос устаревших поездок

Пока поездка активна, устройство водителя должно регулярно присылать координаты. Если их
нет дольше `POSITION_STALE_AFTER` (по умолчанию 60 секунд), сервис просит устройство
прислать координату через `REQUEST_POSITION`. Поездка не отменяется и не завершается.

Цепочка: сканер → очередь → воркеры → Push Service.

1. Сканер раз в `POSITION_CHECK_INTERVAL` выбирает активные поездки без свежих координат.
   Если координат не было ни разу, молчание считается от `started_at`.
2. Очередь имеет ёмкость `POSITION_QUEUE_SIZE`. Повторная постановка одной поездки даёт
   `duplicate`; при переполнении задача пропускается до следующего тика. Сохранение новой
   координаты удаляет поездку из очереди.
3. `POSITION_WORKERS` воркеров вызывают Push Service. По умолчанию используется один
   постоянный gRPC-клиент, созданный при старте. На каждый вызов создаётся
   `context.WithTimeout(PUSH_REQUEST_TIMEOUT)`. Коды `UNAVAILABLE`, `DEADLINE_EXCEEDED`,
   `RESOURCE_EXHAUSTED` различаются в ошибке и метрике. Старая HTTP-реализация сохранена
   и включается через `PUSH_TRANSPORT=http`; интерфейс гейтвея и пул воркеров не изменились.

Метрики пула: `tripgo.stale_checks{result}`, `tripgo.position_requests.queue.size`,
`tripgo.position_requests.workers.active`, `tripgo.position_requests{result}`,
`tripgo.position_requests.duration`. Сохранение координаты — `tripgo.positions.saved`.

Миграция `00003` создаёт частичный индекс `trips_active_stale_idx` для выборки устаревших
поездок. Миграция `00004` создаёт inbox `processed_commands` для идемпотентного consumer'а.

## Как проверить

Автотесты:

```bash
make generate
make lint
make test
make migrate
make test-integration
```

Ручная проверка HTTP/gRPC после `make run`:

```bash
cat > trip.json <<'EOF'
{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
 "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
 "start_point":{"latitude":59.9398,"longitude":30.3146},
 "end_point":{"latitude":59.9290,"longitude":30.3626},
 "price":1450}
EOF

curl -i -X POST localhost:8080/api/v1/trips -H 'content-type: application/json' -d @trip.json
curl -i localhost:8080/api/v1/trips/$TRIP_ID
grpcurl -plaintext -d '{"trip_id":"'$TRIP_ID'"}' \
  localhost:9091 tripgo.trip.v1.TripService/GetTrip
curl -i -X POST localhost:8080/api/v1/trips/$TRIP_ID/finish
rpk topic consume trip.events.v1 --num 1 --brokers "$BROKER_BROKERS"
```

В Redpanda Console из `tripgoctl connect` нужно опубликовать в `trip.commands.v1`:

1. валидную команду из `contracts/events/README.md` с новыми UUID и ключом `driver_id` —
   появится поездка;
2. то же сообщение с тем же `command_id` — второй поездки не будет;
3. битый JSON — сообщение появится в `trip.commands.v1.dlq`, следующие команды продолжат
   обрабатываться.

```bash
rpk topic consume trip.commands.v1.dlq --num 1 --brokers "$BROKER_BROKERS"
rpk group describe trip-service --brokers "$BROKER_BROKERS"
```

После обработки lag группы должен уходить в ноль. Для PR нужен скриншот DLQ-сообщения из
Redpanda Console. Также нужно проверить, что при остановке и возврате брокера процесс не
падает, HTTP продолжает отвечать, а consumer переподключается.

## Принятые решения

**Уровень изоляции.** `ReadCommitted`. Гонки создания закрывает частичный уникальный индекс
на активного водителя, гонки finish — `SELECT … FOR UPDATE`, повтор команд — первичный
ключ `processed_commands.command_id` в той же транзакции.

**Менеджер транзакций.** `Do(ctx, fn)` открывает транзакцию, кладёт её в контекст и вызывает
`fn`. Репозиторий берёт исполнителя из контекста. Ошибка или паника дают `ROLLBACK` на
`context.WithoutCancel`.

**Завершение поездки.** В одной транзакции выполняются блокировка строки, доменный переход
в `completed`, `UPDATE` и история статусов. Событие публикуется только после успешного
коммита; его ошибка не меняет уже успешный бизнес-результат.

**Graceful shutdown.** Сначала прекращают принимать запросы HTTP и gRPC, затем
останавливаются consumer и пул воркеров, закрываются Kafka, PostgreSQL и телеметрия.
Всё ограничено общим `SHUTDOWN_TIMEOUT`.

## Что не сделано

- задания со звёздочкой: сквозная трассировка Kafka/gRPC и server-streaming
  `WatchTripPositions`;
- фильтры `from`, `to`, `limit` для маршрута: их нет ни в HTTP, ни в gRPC-реализации;
- ретраи команд и transactional outbox — это тема следующей лабораторной;
- таймауты HTTP-сервера заданы константами в `internal/container/container.go`.
