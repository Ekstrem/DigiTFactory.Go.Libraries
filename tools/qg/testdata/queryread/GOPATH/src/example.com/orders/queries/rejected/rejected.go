package rejected

import (
	_ "example.com/orders/persistence"                                          // want "QG-204/QG-212 subset.*persistence"
	_ "example.com/orders/storage"                                              // want "QG-204/QG-212 subset.*storage"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres" // want "QG-204/QG-212 subset.*commandrepository/postgres"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/eventbus"                   // want "QG-204/QG-212 subset.*eventbus"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/queryrepository"            // want "QG-204/QG-212 subset.*queryrepository"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"           // want "QG-204/QG-212 subset.*seedworks/events"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
)
