package domain

type ChatAnemicModel struct{}

type ChatAggregate struct {
	model *ChatAnemicModel
}

func NewDefaultChatAnemicModel() *ChatAnemicModel {
	return &ChatAnemicModel{}
}

func NewChatAnemicModel() *ChatAnemicModel {
	return &ChatAnemicModel{}
}

func NewChatAggregate(model *ChatAnemicModel) *ChatAggregate {
	return &ChatAggregate{model: model}
}

func (a *ChatAggregate) ExecuteOperation() error {
	_ = a.model
	return nil
}
