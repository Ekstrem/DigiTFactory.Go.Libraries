package messages

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"

func AcceptedCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Chat", 1)
}

func RejectedMessagesCall() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Messages", 1) // want `QG-619.*Messages.*Chat`
}

func RejectedCompositeMessages() definition.BoundedContextDescription {
	return definition.BoundedContextDescription{ContextName: "Messages", MicroserviceVersion: 1} // want `QG-619.*Messages.*Chat`
}

func RejectedChatMessages() definition.BoundedContextDescription {
	return definition.NewBoundedContextDescription("Chat.Messages", 1) // want `QG-619.*Chat\.Messages.*Chat`
}
