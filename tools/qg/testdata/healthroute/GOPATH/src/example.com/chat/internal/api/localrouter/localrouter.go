package localrouter

import "net/http"

func handler(http.ResponseWriter, *http.Request) {}

type Router interface {
	Get(pattern string, h http.HandlerFunc)
}

func Routes(r Router) {
	r.Get("/chat", handler)
}
