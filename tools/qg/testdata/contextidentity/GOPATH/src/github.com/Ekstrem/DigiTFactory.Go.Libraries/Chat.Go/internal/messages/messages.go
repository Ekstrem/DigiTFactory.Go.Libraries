package messages

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"

func SkippedCoreLibraryPackage() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Other", 1)
}
