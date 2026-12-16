package lookalike

import (
	definition "example.com/lookalike/definition"
	exact "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
)

func CallIgnored() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Other", 1)
}

func CompositeIgnored() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: "Other", MicroserviceVersion: 1}
}

func ExactAccepted() exact.BoundedContextDescription {
	return exact.NewBoundedContextDescription("Chat", 1)
}
