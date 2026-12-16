package skipped

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"

func CleanProduction() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Chat", 1)
}
