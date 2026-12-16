package controllers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func handler(http.ResponseWriter, *http.Request) {}

func Routes(r chi.Router) {
	r.Route("/admin", func(r chi.Router) {
		r.Mount("/hc", http.HandlerFunc(handler))
	})
	r.Handle("/orders", http.HandlerFunc(handler))
}
