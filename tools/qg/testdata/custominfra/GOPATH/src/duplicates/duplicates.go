package duplicates

type EventBus interface{} // want "QG-106.*EventBus"

type EventBusProducer interface{} // want "QG-106.*EventBusProducer"

type EventBusConsumer interface{} // want "QG-106.*EventBusConsumer"

type DurableEventBus interface{} // want "QG-106.*DurableEventBus"

type EventStoreRepository struct{} // want "QG-106.*EventStoreRepository"

type ExpectedVersionEventStoreRepository interface{} // want "QG-106.*ExpectedVersionEventStoreRepository"

type EventHistoryRepository interface{} // want "QG-106.*EventHistoryRepository"

type ReadRepository interface{} // want "QG-106.*ReadRepository"

type ReadModelStore struct{} // want "QG-106.*ReadModelStore"

type AnemicModelRepository interface{} // want "QG-106.*AnemicModelRepository"

type CommandRepository struct{} // want "QG-106.*CommandRepository"

type QueryRepository interface{} // want "QG-106.*QueryRepository"
