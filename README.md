![CI](https://github.com/Ekstrem/DigiTFactory.Go.Libraries/actions/workflows/ci.yml/badge.svg)
[![Go Reference](https://pkg.go.dev/badge/github.com/Ekstrem/DigiTFactory.Go.Libraries.svg)](https://pkg.go.dev/github.com/Ekstrem/DigiTFactory.Go.Libraries)

# DigiTFactory.Go.Libraries

Фреймворк быстрой разработки микросервисов, декомпозированных по субдомену.
Go-порт [DigiTFactory.Libraries](https://github.com/Ekstrem/DigiTFactory.Libraries) (.NET).

## Проблема

При производстве программного обеспечения на основе архитектурного стиля микросервисы очень важным выступает предметно-ориентированное проектирование. У разработчиков очень часто возникают проблемы обучения, фокусировки на тактических паттернах и в принципе чисто технических проблемах. При этом теряется самое главное — моделирование, коммуникация, фиксация на главных задачах бизнеса.

Цель этого проекта — дать продуктовым командам готовую инфраструктуру для разработки микросервисов, с помощью которой разработчики смогут начать разработку быстрее, одновременно проводя своё обучение.

**Никаких тренингов, инфобизнеса, деформаций и дисфункций** — проектируйте и исследуйте!

## Установка

```bash
go get github.com/Ekstrem/DigiTFactory.Go.Libraries@latest
```

## Архитектура

Гексагональная архитектура. Микросервис представлен следующими слоями:

1. **Доменная модель** — агрегаты, объекты-значения, спецификации
2. **Доменные сервисы** — провайдер агрегатов, нотификатор шины событий
3. **Уровень приложения** — обработчики команд и запросов
4. **Уровень инфраструктуры** — реализации репозиториев, шин событий
5. **Уровень хостинга** — HTTP/gRPC серверы

### Строение модели

| Термин | Описание |
|---|---|
| **Подобласть** | Идеально выделенный экспертами предметной области ограниченный контекст |
| **Ограниченный контекст** | Содержит агрегаты и доменные сообщения |
| **Агрегат** | Анемичная модель + границы области (валидаторы и бизнес-операции) |
| **Корень агрегата** | Версионированная сущность — одновременно корневой value object и entity |
| **Бизнес-операция** | Объект-фабрика: валидирует модель → создаёт новую версию агрегата → проецирует доменное событие |

### Важные особенности

1. **Иммутабельность**. Все типы модели намеренно иммутабельны. Изменение агрегатов проводится только через бизнес-операцию, что гарантирует инвариант агрегата и границы транзакционной целостности.
2. **Event Bus в центре**. База данных — лишь адаптер. Центром всех команд является шина доменных событий.

## Состав пакетов

### `seedworks/` — Ядро DDD

Основные тактические паттерны и контракты.

```
seedworks/
├── tacticalpatterns/   # Aggregate, Entity, ValueObject, BusinessOperation, ReadModel
├── characteristics/    # HasKey, HasVersion, HasParent, Paging, CorrelationToken
├── definition/         # BoundedContext, Interaction
├── events/             # DomainEvent, EventBus, EventHandler, Notifier
├── invariants/         # Specification, Validator, ValidateCommand
├── repository/         # CommandRepository, QueryRepository, ReadModelStore, UnitOfWork
├── result/             # AggregateResult, OperationResult, TaskResult
├── monads/             # Result[T], Extensions
├── lifecycle/          # ValueObjectHelper
├── serialization/      # Typed alias registry + v1 JSON envelope + legacy fallback
└── reactive/           # Unsubscriber и race-safe SubscriptionSet
```

### `eventbus/` — Реализации шины событий

| Пакет | Описание | Зависимость |
|---|---|---|
| `eventbus/inmemory` | In-process, для тестов и монолитов | — |
| `eventbus/kafka` | Продакшн, распределённая шина | `segmentio/kafka-go` |
| `eventbus/postgres` | Outbox-паттерн, транзакционная надёжность | `jackc/pgx/v5` |

### `commandrepository/` — Event Store (запись)

Стратегии хранения событий (`commandrepository/strategy.go`):

| Стратегия | Описание |
|---|---|
| `FullEventSourcing` | Все события хранятся, агрегат восстанавливается из полного потока |
| `SnapshotAfterN` | Снимок каждые N событий, чтение: снимок + последующие события |
| `StateOnly` | Только текущее состояние агрегата (без истории событий) |

| Пакет | Хранилище | Зависимость |
|---|---|---|
| `commandrepository/postgres` | PostgreSQL | `jackc/pgx/v5` |
| `commandrepository/mongo` | MongoDB | `mongo-driver` |

### `queryrepository/` — Read Store (чтение)

| Пакет | Хранилище | Зависимость |
|---|---|---|
| `queryrepository/postgres` | PostgreSQL | `jackc/pgx/v5` |
| `queryrepository/redis` | Redis | `go-redis/v9` |
| `queryrepository/scylla` | ScyllaDB / Cassandra | `gocql` |

## Статус текущего PR

Изменения относятся к конкретному PR/SHA и не относятся к `@latest` до отдельно авторизованной публикации.
Наличие green local/hosted tests не означает release или поддержку распределённого профиля.

- **Core:** SeedWorks + InMemory + PostgreSQL FullEventSourcing + mapped Read Store + Rebuild имеют unit,
  Linux race и real-PostgreSQL CI gates, включая двунаправленный внешний .NET Npgsql oracle на чистой БД.
- **Experimental adapters:** Postgres Outbox, SnapshotAfterN, StateOnly, Kafka, MongoDB, Redis и Scylla
  проходят собственные real-service CI suites. Они не становятся verified/release-ready автоматически:
  сохраняются ограничения по exactly-once, tombstones, backfill, live-write coordination и legacy migration.
- **Не выбирать как verified:** распределённые Cqrs/Ceqrs и любой generated distributed profile требуют
  отдельного end-to-end доказательства. Наличие пакета или зелёного adapter job не означает поддержку профиля.

## Быстрый старт

### Определение доменного события и обработчика

```go
package main

import (
    "context"
    "log/slog"

    "github.com/Ekstrem/DigiTFactory.Go.Libraries/eventbus/inmemory"
    "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
    "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
    "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
    "github.com/google/uuid"
)

type OrderHandler struct{}

func (h *OrderHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
    slog.Info("order event received",
        "aggregate", event.AggregateID,
        "version", event.Version,
    )
    return nil
}

func main() {
    bus := inmemory.New(slog.Default())
    handler := &OrderHandler{}
    // Durable handler выполняется до обычных projection handlers; его ошибка
    // возвращается из Publish. Подписка идёт по bounded context, не по event name.
    bus.SubscribeDurable("Orders", handler)

    command := events.NewCommandToAggregateNow(uuid.New(), "CreateOrder", "@BE")
    event := events.NewDomainEvent(
        uuid.New(), 0, command, map[string]any{},
        definition.NewBoundedContextDescription("Orders", 1), result.Success, "",
    )
    if err := bus.Publish(context.Background(), event); err != nil {
        slog.Error("publish order event", "error", err)
    }
}
```

### Каноническая операция агрегата

`Commit[T]` связывает old/new модель одного static типа и задаёт command/state стадии явно:

```go
operationResult := tacticalpatterns.Commit(actedOn, resulting, boundedContext).
    ValidateCommand(DisplayNameRequired{}).
    ValidateState(OrderStateConsistent{}).
    ToAggregateResult()

event, err := events.NewDomainEventFromResultChecked(operationResult)
```

Все command-спецификации вычисляются один раз; после command Exception state не вычисляется. Используйте
`WithoutCommandValidation`, `WithoutStateAssertions` и `WithoutValidation` только как явные терминалы без
отбрасывания зарегистрированных правил. Success/WithWarnings publishable; Exception/unknown status возвращают
`events.ErrAggregateResultNotPublishable` и nil event. Input-aware validators хранят только неизменяемый
приватный input и не помещают его в модель, changed VO, событие или логи.

Для реального command pipeline используйте `tacticalpatterns.AggregateExecutor`: Success/WithWarnings
публикуются только после синхронного `PublishFunc`, а Exception не публикуется. Для PostgreSQL Core
используйте `SaveEventExpected`, domain `Rehydrator`, mapped Read Store и общий Rebuild `Apply`; их
поведение и ограничения проверяются integration-тестами, а не этим кратким примером.

### Статические QG tools

Отдельный `tools/qg` module собирает `dtfqg` с 34 ограниченными анализаторами и соответствующими QG-subsets.
Это не Roslyn parity и не замена поведенческим тестам; полный перечень, матрица и пределы каждого analyzer
описаны в edm-go `qg-catalog.md`, `quality-gates.md` и `tools/qg/README.md`. Отдельный `packaging_test.go`
проверяет Go-аналог QG-617 (analyzer tooling не входит в библиотечный module). QG-618 Go-структурная
проверка находится в edm-go templates (`structure.yaml` + `check_structure.py`).

CI запускает nested tests/vet/build/race, `go vet -vettool` integration smoke и прямой enforcing gate:

```bash
./dtfqg ./seedworks/...
```

Именно прямой запуск обязан завершаться без diagnostics; локально проверено, что `go vet -vettool` может
вернуть 0 даже при JSON diagnostics, поэтому один его exit code не является достаточным доказательством.

## CI/CD

Pipeline запускается автоматически на push в `main`, при PR и для tag `v*`:

1. **Verify** — `go mod verify`, `go mod tidy -diff`, `gofmt`, `go build`, `go vet`,
   `go test -json`; `test-manifest.json` требует реальные top-level тесты и запрещает skip.
2. **Race** — отдельный Linux `go test -race -count=1 ./...` с CGO.
3. **PostgreSQL integration** — реальный PG16 для `commandrepository/postgres`,
   `queryrepository/postgres` и `eventbus/postgres`, без skip.
4. **Other real services** — Redis, MongoDB replica set, Kafka KRaft и ScyllaDB имеют отдельные required jobs.
5. **Lint** — закреплённая версия golangci-lint и `.golangci.yml`, не `latest`.
6. **Release** — только после всех required jobs, из того же чистого source revision/tag и только при
   отдельном разрешении на публикацию.

Наличие workflow не равно PASS: проверяйте фактический run и точный SHA. Перед использованием новых API
фиксируйте проверенную ревизию и повторяйте эти gates.

### Публикация новой версии

```bash
git tag v0.2.0
git push --tags
```

Модуль автоматически появится на [pkg.go.dev](https://pkg.go.dev/github.com/Ekstrem/DigiTFactory.Go.Libraries).

## Зависимости

| Пакет | Версия | Назначение |
|---|---|---|
| `google/uuid` | v1.6.0 | Генерация UUID |
| `jackc/pgx/v5` | v5.7.2 | PostgreSQL драйвер |
| `segmentio/kafka-go` | v0.4.47 | Kafka клиент |
| `mongo-driver` | v1.17.2 | MongoDB драйвер |
| `go-redis/v9` | v9.7.0 | Redis клиент |
| `gocql` | v1.7.0 | ScyllaDB/Cassandra драйвер |

## Лицензия

См. [MIT-LICENSE](LICENSE).
