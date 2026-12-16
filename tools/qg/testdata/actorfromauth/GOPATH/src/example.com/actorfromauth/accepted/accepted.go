package accepted

type CreateChatCommand struct {
	ChatID           string
	Title            string
	ActorID          string `json:"actorId"`
	ClientID         string `json:"clientID"`
	ClientIdentifier string `json:"clientIdentifier"`
	OwnerID          string `json:"ownerId"`
}

type UpdateChatCommand struct {
	ChatID  string
	ActorID string
}

type LowercaseFieldCommand struct {
	clientId string
}

type TagCaseCommand struct {
	Owner string `json:"ClientId"`
}

type TagLikeCommand struct {
	Owner string `json:"clientIdValue"`
}

type LookalikeMethodCommand struct{}

func (LookalikeMethodCommand) ClientID() string { return "" }

func (LookalikeMethodCommand) ClientIdentifier() string { return "" }

type NonCommandHolder struct {
	ClientId string `json:"clientId"`
}

type Service struct{}

func (Service) ClientId() string { return "" }
