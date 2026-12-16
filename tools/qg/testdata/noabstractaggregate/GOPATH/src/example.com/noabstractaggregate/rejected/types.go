package rejected

type AbstractAggregateFactory struct{} // want `QG-004/QG-602.*AbstractAggregateFactory`

type DynamicAggregateRoot interface{} // want `QG-004/QG-602.*DynamicAggregateRoot`

type DynamicAnemicModel struct{} // want `QG-004/QG-602.*DynamicAnemicModel`

type DynamicValueObject = int // want `QG-004/QG-602.*DynamicValueObject`

type DynamicBoundedContextScope interface { // want `QG-004/QG-602.*DynamicBoundedContextScope`
	Close()
}

type DynamicCollectionValueObject struct{} // want `QG-004/QG-602.*DynamicCollectionValueObject`

type MetadataBusinessOperation struct{} // want `QG-004/QG-602.*MetadataBusinessOperation`

type ModelMerger = struct{} // want `QG-004/QG-602.*ModelMerger`

type Aggregate[T any] struct{} // want `QG-004/QG-602.*Aggregate.*type parameters`

type PairAggregate[T any] struct{}

type DynamicValueObjectExtra struct{}

type abstractAggregateFactory struct{}

type ModelMergerImpl struct{}
