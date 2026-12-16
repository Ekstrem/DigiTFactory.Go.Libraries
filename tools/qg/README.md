# dtfqg — focused Go quality-gate analyzers

`dtfqg` is a separate Go 1.23 `go/analysis` tools module. It resolves exact DigiTFactory packages and symbols with `go/types`; same-named lookalikes are not accepted as proof. Generated files (the standard `Code generated ... DO NOT EDIT.` marker) and `_test.go` files are excluded from production diagnostics.

The 34 implemented analyzers are deliberately limited static checks, **not full .NET/Roslyn parity and not
runtime QG proof**. The current 102-rule .NET catalog and per-rule Go status are in the edm-go
`qg-catalog.md`. A packaging test (`packaging_test.go`) enforces the separate-module boundary for QG-617.

| Analyzer | Implemented static subset | Important limits |
|---|---|---|
| `specresult` | Semantic **QG-018**: every local production `DomainResult()` implementation has exactly one unconditional top-level return of the exact `result.Exception` or `result.WithWarnings` constant | Rejects Success, other constants, fields, calls, bare and conditional/multi-path returns. A broader flow analysis could prove some rejected code. No runtime severity behavior is established |
| `specpure` | Semantic **QG-024** subset: concrete specifications must be zero-field structs and their type/method declarations must not reference forbidden infrastructure | Every field is rejected, including private/input-aware/VO-like fields and embedding. Go has no readonly fields and `ValueObject = any`, so the .NET immutable-input contract is not claimed. Infrastructure usage by unrelated declarations in the same file does not taint a specification |
| `operationresult` | **QG-017** direct `tacticalpatterns.Commit` return provenance and canonical terminals; **QG-023** raw `AggregateResult` constructors; **QG-025** repeated zero-field specification types in one command/state stage | Dynamic/interprocedural provenance is not inferred. Interface and stateful/input-aware specifications are not unambiguous duplicates and are skipped by QG-025; QG-024 still applies separately. Direct executor callbacks are pass-through boundaries, but raw constructors inside them remain QG-023 violations |
| `publishable` | Limited **QG-112** direct/local flow into `Publish`/`PublishAsync` on the exact `events.EventBusProducer`, including concrete and pointer-receiver implementations | Tracks local `var`/`:=` initializers, not reassignment, control flow, reflection, unsafe or interprocedural factories. Unknown external events are outside the proof and are not compliance evidence. The runtime checked conversion remains mandatory |
| `domaindeps` | **QG-001/QG-107**: exact AnemicModel consumer packages cannot directly import infrastructure roots | Direct imports only; framework packages skipped; stdlib broadly allowed |
| `queryread` | **QG-204/QG-212**: `/query`/`/queries` packages cannot directly import Event Store, bus, command repositories, persistence/storage | Package-path scope only; no DI ownership proof |
| `handlerscope` | **QG-203/QG-213**: handler paths cannot directly call exact `Commit`, event factories or raw result constructors | Direct calls only; hidden domain logic through helpers not detected |
| `noimplemented` | **QG-603**: builtin panic with constant TODO/not-implemented marker | Panic-only subset; returned placeholder errors and empty bodies are not detected |
| `custominfra` | **QG-106/QG-301**: duplicate framework infrastructure names, concrete non-generic EventBus/EventStore implementations | Generic repository and arbitrary custom types not checked |
| `api` | **QG-401**: chi/v5 PUT/PATCH/DELETE route methods | chi-only; no general net/http, ASP.NET QG-410 or QG-402 inference |
| `contextidentity` | **QG-619**: direct BoundedContextDescription matches module-derived context | Marker-interface reflection and all indirect descriptors not modeled |
| `serialization` | **QG-311/QG-309**: direct JSON marshal/unmarshal of changed-VO extraction | Exact changed-VO boundary; arbitrary serializer registries not proven |
| `eventversion` | **QG-312/QG-705**: simple `GetEventCount + 1` version flow | Dynamic data flow not tracked; runtime version tests mandatory |
| `anemicmodel` | **QG-010/QG-006/QG-011/QG-008**: `*AnemicModel` implements exact interface; no exported fields/Set*; no direct pointer-receiver field writes | Pointer alias mutation, VO markers and QG-013/014/015 not exhaustively proven |
| `aggregatecontract` | **QG-005/QG-007**: aggregate type has private fields, `New<Type>` factory and exported business methods returning exact `AggregateResult` | Go has no `IAggregate`/static constructor; name/factory/return adaptation, not full parity |
| `anemicfactory` | **QG-012**: `AnemicModel`/`DefaultAnemicModel` has the Go `New...` uuid factory | Go factories are not type members; allowed names are enumerated |
| `specinterface` | **QG-016**: `*Validator`/`*Assertion` and domain `*Rule`/`*Spec` types implement exact framework spec interfaces | Name-based subset; imperative ad-hoc validation not detected |
| `internalimpl` | **QG-020**: exported structs in `/implementation` packages are rejected | Path/export analogue; Go `/internal` itself is compiler-enforced |
| `noabstractaggregate` | **QG-004/QG-602**: banned metadata-driven type names and generic `Aggregate[T]` | Name/generic declaration subset; framework type usage not inferred |
| `requestdto` | **QG-206**: command/query DTO may not be or contain domain model types | Go `ValueObject = any` has no `IValueObject` marker; structural subset only |
| `controllers` | **QG-410**: `*Controller` types in API packages must follow command/query/internal naming | No ASP.NET attributes; Go naming-zone subset, route prefixes/verbs not inferred |
| `httpclient` | **QG-609**: direct `net/http.Client` creation is rejected outside `cmd`/`main` composition roots | Go has no `IHttpClientFactory`; injection/reuse guidance only |
| `materialization` | **QG-616**: local `slices.Collect(iter.Seq param)` followed by len/index/range without mutation | Simple-local only; aliases, fields, returns and interprocedural flow excluded |
| `storagecontract` | **QG-301/QG-302**: custom `CommandDbContext` structs and concrete `*ReadRepository` types in consumers | Naming subset; library adapters and framework packages exempt |
| `projectioncontract` | **QG-304/QG-305/QG-306**: `*EventHandler` implements exact handler interface, contains Version comparison and `Upsert` call | Presence checks, not idempotency/upsert correctness; Go projection may live in functions |
| `handlerlogic` | **QG-202/QG-203**: `*Handler` не вызывает exact `NewAggregate` и не ссылается на `*Validator`/`*Assertion` | Direct-call/name subset; hidden helper validation not detected |
| `commandcorrelation` | **QG-207**: `*Command` carries `CorrelationToken` uuid.UUID field/method | Handler `GetByCorrelationToken` dedup behavior remains runtime-tested |
| `actorfromauth` | **QG-209**: `*Command` не содержит exported ClientId/JSON clientId | Static anti-pattern; verified auth context remains conditional behavior |
| `providercontract` | **QG-101/102/103/104/109/110**: legacy AggregateProvider/Notifier/BusAdapter contracts and provider-retrieval ban | Only when legacy names exist; main Go path uses AggregateExecutor/DurableEventBus |
| `retrypolicy` | **QG-613**: API/application retry loops with exact `time.Sleep`/`time.After` rejected | No Polly canonical package; infrastructure retry/backoff remains allowed |
| `contractsdeps` | **QG-501/QG-502**: ReadModel+Version in readmodel/contracts; contracts ban Api/Application/Storage imports | Placement/direct-import subset; no transitive graph |
| `healthroute` | **QG-614**: chi API routes must include `/hc` or `*health*` route | Presence only; behavior test still mandatory |
| `providerscope` | **QG-210/QG-211**: legacy command `*Handler` needs Provider field/factory; AggregateProvider outside commands is rejected | Legacy-path subset only; main Go path is AggregateExecutor |
| `dependencyregistration` | **QG-105**: local `RegisterDependencies` symbol must reference Provider and observer/subscribe/notifier | Legacy composition-name subset; no Autofac/DI runtime proof |

## Analyzer-specific boundaries

### `specresult`

Import aliases and result-type aliases are resolved with `go/types`. Promoted local methods are checked at their declaration. A method supplied by a dependency is not re-analyzed; run the analyzer on that declaring package as well. A body-less `DomainResult` declaration is diagnosed as unavailable.

### `specpure`

The initial infrastructure denylist covers `database/sql`, `io`, `os`, `net` and their subpackages, common PostgreSQL/Kafka/Mongo/Redis integrations, DigiTFactory repository/event-bus packages, and conventional `application`, `infrastructure`, `storage`, `domainservices` and `api` path segments. This is a conservative source subset, not a proof that all remaining code is pure.

Zero-field is intentionally stricter than the runtime builder's input-aware validator capability. A private field is not statically immutable in Go; do not claim that such a field satisfies this analyzer.

### `operationresult`

Accepted canonical returns include:

- `Commit(...).WithoutValidation()`;
- `Commit(...).ValidateCommand(...).WithoutStateAssertions()`;
- `Commit(...).WithoutCommandValidation().WithoutStateAssertions()`;
- command/state chains ending in `ToAggregateResult()` after one or more state assertions.

Raw `result.NewAggregateResult*` calls, `new(result.AggregateResult)` and `AggregateResult` composite literals are rejected outside the exact SeedWorks runtime packages that implement the framework. Returning an existing value or hiding a terminal behind a helper is not direct QG-017 provenance.

Only zero-field concrete specification types are unambiguous QG-025 duplicates. Pointer/value forms of the same type count as one type; the same type in different stages is allowed. The analyzer reports the first repeated occurrence per type/stage and never changes runtime slices or deduplicates reasons.

### `publishable`

The analyzer rejects direct/local publication of:

- a manual `events.NewDomainEvent` or `events.DomainEvent` with direct/local `result.Exception` or an exact `result.Unknown` constant when that constant exists;
- a manual event that uses `result.AggregateResult`, including a `ResultStatus` copy through a local;
- legacy `events.NewDomainEventFromResult`, because its error is not exposed at the publication boundary (`unchecked`).

`events.NewDomainEventFromResultChecked` is accepted by this static subset even when the caller ignores the error: the runtime guard rejects Exception/unknown and returns a nil event. This is not permission to ignore errors, publish nil, construct manual events, or bypass `AggregateExecutor`.

### Layer, lifecycle and recent analyzers

- `domaindeps`/`queryread`/`handlerscope` use the package path for layer attribution and check direct imports
  or direct calls only. They do not perform a full module dependency graph or interprocedural analysis.
- `noimplemented` is intentionally narrower than .NET `NotImplementedException`: it flags only builtins with a
  direct TODO/not-implemented panic string.
- `custominfra` detects duplicate local framework interface names and concrete non-generic event-bus/event-store
  implementations; aliases to the framework and the framework's own packages are accepted.
- `api` only understands the exact chi/v5 `Router` interface. QG-410 ASP.NET controller naming and QG-402
  route-prefix rules are not mechanically portable to Go and are documented as N/A.
- `contextidentity` is an explicit Go adaptation of new QG-619: Go has no `IBoundedContext` marker interface, so
  direct calls/literals of `definition.BoundedContextDescription` are matched against the module base context
  (first dot-separated segment), or the path segment before `/internal` in GOPATH fixtures. It does not claim
  QG-618's cross-package single-context enforcement.
- `serialization` catches direct/local JSON use on `GetChangedValueObjects()`,
  `DomainEvent.ChangedValueObjects`, or `DomainEventEntry.ChangedValueObjectsJSON`; it is not a registry proof.
- `eventversion` catches direct or simple-local `GetEventCount(...) + 1`; it reports only and never edits.
- `anemicmodel` checks exact AnemicModel identity, exported fields, and explicit local `Set*` methods. It does not
  port Go-absent marker interfaces or prove all pointer mutation paths.

### `domaindeps`, `queryread`, `handlerscope`

These analyzers use package-path scope for layers where Go has no attributes/marker interfaces. `domaindeps`
skips the core library package tree because it owns the infrastructure ports. `queryread` recognizes only
`query`/`queries` path segments. `handlerscope` checks only direct calls to exact framework constructors in
`api`/`httpapi`/`handlers`/`commands`/`application` path segments. Transitive imports and hidden helper
abstractions are not proven.

### `custominfra`, `api`, `noimplemented`

`custominfra` catches duplicate infrastructure names and exact non-generic event bus/store interface
implementations. Generic repositories and arbitrary custom implementations are not fully detected. `api` is
the chi/v5 route-verb subset of QG-401; it does not apply to other routers and does not port the .NET QG-410
controller-name rule. `noimplemented` intentionally covers only TODO-shaped builtin panics.

### `contextidentity`

Expected context is derived from `pass.Module.Path` base (first dot-separated segment), with a GOPATH
`/internal` fallback for analyzer fixtures. Only direct exact `definition.NewBoundedContextDescription` calls
and `definition.BoundedContextDescription` literals are checked. This is a Go adaptation of QG-619, not a
port of its .NET marker-interface/assembly analysis.

### `serialization`, `eventversion`, `anemicmodel`

These are narrow data-flow/source subsets. `serialization` only follows simple initializers from
`GetChangedValueObjects`, `DomainEvent.ChangedValueObjects`, and `DomainEventEntry.ChangedValueObjectsJSON`.
`eventversion` only detects simple `GetEventCount + 1` flows. `anemicmodel` only checks names, exported fields,
and explicit local `Set*` methods on exact AnemicModel implementers. None replaces behavioral version, replay,
serialization, or mutation tests.

## Test, vet, and build the nested module

Run from `tools/qg`:

```bash
go mod verify
go mod tidy -diff
gofmt -w *.go cmd/dtfqg/main.go
go vet ./...
go test -count=1 ./...
go build -o /tmp/dtfqg ./cmd/dtfqg
```

The nested module is independent of the repository root module. Fixtures under `testdata/GOPATH/src` provide the exact fake import paths; no root `replace` or root runtime dependency is needed. No race result is implied by these commands; CI has a separate race step.

### Packaging boundary — QG-617

`packaging_test.go` also checks the Go analogue of QG-617: the root library module must not require
`golang.org/x/tools` or import `go/analysis`/`golang.org/x/tools/go/analysis` from production files, while
`tools/qg` must remain a distinct nested tools module. The test locates the repository root independently of
the test working directory. It is a module/import boundary check, not a NuGet DLL check.

QG-618 has no Roslyn analyzer in .NET either: its Go-adapted structural checker and `structure.yaml` template
live in the edm-go skill package (`languages/go/templates/`), not in this analyzer module.

## Enforce diagnostics

A direct analyzer run is the enforcing gate used by CI:

```bash
cd /path/to/DigiTFactory.Go.Libraries
/tmp/dtfqg ./seedworks/...
```

Diagnostics make the direct command exit non-zero. A clean direct run on the selected packages is required; compilation alone is not QG evidence.

In one Windows/Go 1.26 harness, direct multichecker invocation returned `matched no packages` for valid patterns
even from the module root, while `go vet -vettool` loaded the same packages. Treat that as an unresolved
runner/environment failure, not as clean analyzer evidence; re-check the direct gate in a clean Linux CI run.

The `go vet` integration form is also exercised:

```bash
go vet "-vettool=/tmp/dtfqg" ./seedworks/...
```

On the locally tested toolchain, `go vet -vettool` emitted analyzer diagnostics as JSON but returned exit code 0 for a knowingly non-clean consumer, while the direct command returned non-zero. Therefore the vet invocation is an integration smoke check and **must not be the sole diagnostic-enforcement gate**. CI runs both commands.

`go vet` can also reuse cached analysis results after the analyzer binary changes. When validating a changed
analyzer or a known violation, use a fresh `GOCACHE` (or `go vet -a`) and inspect diagnostics; cached clean JSON
is not evidence that the new analyzer ran.

For a consumer, run the same binary against its production domain packages with that consumer's actual module configuration. Do not treat excluded packages, dynamic cases or an analyzer-specific clean result as full QG coverage, and do not leave a development `replace` in CI/release dependency evidence.
