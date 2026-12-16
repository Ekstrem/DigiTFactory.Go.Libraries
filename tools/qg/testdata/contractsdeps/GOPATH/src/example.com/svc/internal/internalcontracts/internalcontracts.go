package internalcontracts

import (
	"example.com/svc/internal/commands" // want `QG-502.*commands`

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository" // want `QG-502.*commandrepository`
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/queryrepository"   // want `QG-502.*queryrepository`
)

type Local struct {
	Command commands.Command
	Query   queryrepository.Repository
	Write   commandrepository.Repository
}
