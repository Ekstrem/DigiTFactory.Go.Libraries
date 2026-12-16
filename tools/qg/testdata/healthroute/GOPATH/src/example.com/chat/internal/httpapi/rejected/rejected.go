package rejected

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func handler(http.ResponseWriter, *http.Request) {}

func Routes(r chi.Router) {
	r.Get("/chat", handler) // want `QG-614.*health`
	r.Post("/admin", handler)
	r.Handle("/admin/other", http.HandlerFunc(handler))
	r.HandleFunc("/admin/func", handler)
	r.Method("GET", "/admin/method", http.HandlerFunc(handler))
	r.MethodFunc("GET", "/admin/methodfunc", http.HandlerFunc(handler))
	r.Route("/admin/route", func(r chi.Router) {
		r.Get("/sub", handler)
	})
	r.Mount("/admin/mount", http.HandlerFunc(handler))
	r.Connect("/admin/connect", handler)
	r.Trace("/admin/trace", handler)
}
