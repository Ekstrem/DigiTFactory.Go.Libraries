package skipped

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"

func TestOnlyMismatch() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Other", 1)
}
