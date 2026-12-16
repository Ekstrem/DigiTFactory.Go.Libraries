package rejected

type FieldCommand struct {
	ClientId string // want `QG-209.*ClientId`
}

type MethodCommand struct{}

func (MethodCommand) ClientId() string { return "" } // want `QG-209.*ClientId`

type PointerMethodCommand struct{}

func (*PointerMethodCommand) ClientId() string { return "" } // want `QG-209.*ClientId`

type TagCommand struct {
	Owner string `json:"clientId"` // want `QG-209.*clientId`
}

type TagOptionsCommand struct {
	Owner string `json:"clientId,omitempty"` // want `QG-209.*clientId`
}

type BothCommand struct {
	ClientId string `json:"clientId"` // want `QG-209.*ClientId`
}

type TagOnOtherFieldCommand struct {
	ClientIdentifier string `json:"clientId"` // want `QG-209.*clientId`
}
