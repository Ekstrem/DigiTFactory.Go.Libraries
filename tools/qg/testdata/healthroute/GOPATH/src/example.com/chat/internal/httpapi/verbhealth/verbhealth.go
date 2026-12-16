package verbhealth

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func handler(http.ResponseWriter, *http.Request) {}

func Routes(r chi.Router) {
	r.Handle("/hc", http.HandlerFunc(handler))
	r.HandleFunc("/healthz", handler)
	r.Method("GET", "/health", http.HandlerFunc(handler))
	r.MethodFunc("GET", "/healthz", http.HandlerFunc(handler))
	r.Connect("/health", handler)
	r.Trace("/health", handler)
}
