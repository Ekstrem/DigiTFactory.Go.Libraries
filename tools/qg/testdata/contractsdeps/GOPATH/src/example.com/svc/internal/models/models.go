package models

type OrderReadModel struct { // want `QG-501.*OrderReadModel`
	Version int
}

type MethodReadModel struct{} // want `QG-501.*MethodReadModel`

func (MethodReadModel) Version() int { return 0 }

type PointerMethodReadModel struct{} // want `QG-501.*PointerMethodReadModel`

func (*PointerMethodReadModel) Version() int { return 0 }

type OrderDetailsReadModel struct {
	Note  string
	Order *OrderReadModel
}

type AliasReadModel = OrderReadModel

type InterfaceReadModel interface {
	Version() int
}
