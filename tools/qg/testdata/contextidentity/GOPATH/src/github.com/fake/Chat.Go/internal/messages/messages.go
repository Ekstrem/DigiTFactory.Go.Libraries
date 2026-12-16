package messages

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"

const acceptedName = "Chat"
const rejectedName = "Messages"

var dynamicName = "Other"

func AcceptedCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Chat", 1)
}

func AcceptedCaseInsensitiveCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("chat", 1)
}

func AcceptedConstantCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription(acceptedName, 1)
}

func AcceptedConstantExpressionCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Ch"+"at", 1)
}

func AcceptedComposite() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: "Chat", MicroserviceVersion: 1}
}

func AcceptedConstantComposite() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: acceptedName, MicroserviceVersion: 1}
}

func MultipleExpectedDescriptors() []definition.BoundedContextDescription {
	return []definition.BoundedContextDescription{
		definition.NewBoundedContextDescription("Chat", 1),
		{ContextName: "chat", MicroserviceVersion: 2},
		{ContextName: "Ch" + "at", MicroserviceVersion: 3},
		{ContextName: acceptedName, MicroserviceVersion: 4},
	}
}

func RejectedCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Other", 1) // want `QG-619.*Other.*Chat`
}

func RejectedComposite() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: "Other", MicroserviceVersion: 1} // want `QG-619.*Other.*Chat`
}

func RejectedConstantComposite() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: rejectedName, MicroserviceVersion: 1} // want `QG-619.*Messages.*Chat`
}

func RejectedUnkeyedComposite() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{"Other", 1} // want `QG-619.*Other.*Chat`
}

func NonConstantCallSkipped() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription(dynamicName, 1)
}

func NonConstantCompositeSkipped() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: dynamicName, MicroserviceVersion: 1}
}

func MultipleDescriptorsSamePackage() []definition.BoundedContextDescription {
	return []definition.BoundedContextDescription{
		definition.NewBoundedContextDescription("Chat", 1),
		definition.NewBoundedContextDescription("Other", 2),                                   // want `QG-619.*Other.*Chat`
		definition.BoundedContextDescription{ContextName: "Messages", MicroserviceVersion: 3}, // want `QG-619.*Messages.*Chat`
	}
}
