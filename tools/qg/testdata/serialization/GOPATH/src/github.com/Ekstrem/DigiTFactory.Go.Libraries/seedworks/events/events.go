package events

type DomainEvent struct {
	ChangedValueObjects map[string]any
	OtherValueObjects   map[string]any
}
