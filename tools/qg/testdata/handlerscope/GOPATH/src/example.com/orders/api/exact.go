package api

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"

func ExactEvent() *events.DomainEvent {
	return events.NewDomainEvent(nil, 0, nil, nil, nil, 0, "") // want "QG-203/QG-213 subset.*events.NewDomainEvent"
}
