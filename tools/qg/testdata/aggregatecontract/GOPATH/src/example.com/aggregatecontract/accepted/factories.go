package accepted

func NewAggregate(model *MessageModel) *Aggregate {
	return &Aggregate{model: model}
}

func NewChatAggregate(model *MessageModel) ChatAggregate {
	return ChatAggregate{model: model}
}
