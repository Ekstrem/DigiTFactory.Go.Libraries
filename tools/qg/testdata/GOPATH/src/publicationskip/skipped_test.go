package publicationskip

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func TestOnly(bus events.EventBusProducer) error {
	return bus.Publish(nil, events.NewDomainEvent(nil, 1, nil, nil, nil, result.Exception, ""))
}
