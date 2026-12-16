package routes

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func handler(http.ResponseWriter, *http.Request) {}

func AcceptedRoutes(router chi.Router) {
	router.Get("/orders", handler)
	router.Post("/orders", handler)
	router.Head("/orders", handler)
	router.Options("/orders", handler)
	router.Connect("/orders", handler)
	router.Trace("/orders", handler)
	router.Handle(http.MethodGet, "/orders", http.HandlerFunc(handler))
	router.HandleFunc("POST", "/orders", handler)
	router.Method("GET", "/orders", http.HandlerFunc(handler))
	dynamic := "PATCH"
	router.Handle(dynamic, "/orders", http.HandlerFunc(handler))
	router.HandleFunc(dynamic, "/orders", handler)
	router.Method(dynamic, "/orders", http.HandlerFunc(handler))
}

func RejectedRoutes(router chi.Router) {
	router.Put("/orders", handler)                                        // want "QG-401.*Put"
	router.Patch("/orders", handler)                                      // want "QG-401.*Patch"
	router.Delete("/orders", handler)                                     // want "QG-401.*Delete"
	router.Handle("PATCH", "/orders", http.HandlerFunc(handler))          // want "QG-401.*Handle.*PATCH"
	router.HandleFunc("DELETE", "/orders", handler)                       // want "QG-401.*HandleFunc.*DELETE"
	router.Method("PUT", "/orders", http.HandlerFunc(handler))            // want "QG-401.*Method.*PUT"
	router.Method(http.MethodPatch, "/orders", http.HandlerFunc(handler)) // want "QG-401.*Method.*PATCH"
	const localMethod = "DELETE"
	router.Handle(localMethod, "/orders", http.HandlerFunc(handler)) // want "QG-401.*Handle.*DELETE"
}

func ClientRequestsUseForbiddenVerbs() {
	_, _ = http.NewRequest(http.MethodPut, "http://example.test/orders", nil)
	_, _ = http.NewRequest(http.MethodPatch, "http://example.test/orders", nil)
	_, _ = http.NewRequest(http.MethodDelete, "http://example.test/orders/1", nil)
}

func MethodComparisons(method string) bool {
	return method == http.MethodPut ||
		method == http.MethodPatch ||
		method == http.MethodDelete ||
		strings.EqualFold(method, "PUT") ||
		strings.EqualFold(method, "PATCH") ||
		strings.EqualFold(method, "DELETE")
}

type LocalRouter struct{}

func (LocalRouter) Put(pattern string, handler http.HandlerFunc)                {}
func (LocalRouter) Patch(pattern string, handler http.HandlerFunc)              {}
func (LocalRouter) Delete(pattern string, handler http.HandlerFunc)             {}
func (LocalRouter) Handle(method, pattern string, handler http.Handler)         {}
func (LocalRouter) HandleFunc(method, pattern string, handler http.HandlerFunc) {}
func (LocalRouter) Method(method, pattern string, handler http.Handler)         {}

func LocalRouterCalls(router LocalRouter) {
	router.Put("/", handler)
	router.Patch("/", handler)
	router.Delete("/", handler)
	router.Handle("PATCH", "/", http.HandlerFunc(handler))
	router.HandleFunc("DELETE", "/", handler)
	router.Method("PUT", "/", http.HandlerFunc(handler))
}
