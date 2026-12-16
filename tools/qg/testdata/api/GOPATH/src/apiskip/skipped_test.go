package apiskip

import "github.com/go-chi/chi/v5"

func TestOnly(router chi.Router) {
	router.Put("/", nil)
	router.Patch("/", nil)
}
