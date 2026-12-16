package routehealth

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func handler(http.ResponseWriter, *http.Request) {}

func Routes(r chi.Router) {
	r.Route("/admin", func(r chi.Router) {
		r.Get("/sub", handler)
	})
	r.HandleFunc("/health", handler)
}
