package actorfromauthfixture

type FixtureCommand struct {
	ClientId string `json:"clientId"`
}

type FixtureMethodCommand struct{}

func (FixtureMethodCommand) ClientId() string { return "" }
