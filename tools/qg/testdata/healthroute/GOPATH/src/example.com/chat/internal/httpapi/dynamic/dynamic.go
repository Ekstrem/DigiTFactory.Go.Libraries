package dynamic

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func handler(http.ResponseWriter, *http.Request) {}

func Routes(r chi.Router, pattern string) {
	r.Get(pattern, handler)
	dynamicPath := "/chat"
	r.Post(dynamicPath, handler)
}
