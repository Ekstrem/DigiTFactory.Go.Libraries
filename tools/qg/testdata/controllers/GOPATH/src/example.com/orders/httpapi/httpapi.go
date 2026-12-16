package httpapi

type OrdersController struct{} // want `QG-410.*OrdersController`

type MyCommandController struct{} // want `QG-410.*MyCommandController`

type CommandController struct{}

type QueryController struct{}

type InternalAdminController struct{}

type InternalController struct{}

type OrdersHandler struct{}

type Handler struct{}

type BaseController interface {
	Handle()
}

type AliasController = OrdersController
