package chi

import "net/http"

type Router interface {
	Get(pattern string, handler http.HandlerFunc)
	Post(pattern string, handler http.HandlerFunc)
	Put(pattern string, handler http.HandlerFunc)
	Patch(pattern string, handler http.HandlerFunc)
	Delete(pattern string, handler http.HandlerFunc)
	Head(pattern string, handler http.HandlerFunc)
	Options(pattern string, handler http.HandlerFunc)
	Connect(pattern string, handler http.HandlerFunc)
	Trace(pattern string, handler http.HandlerFunc)
	Handle(method string, pattern string, handler http.Handler)
	HandleFunc(method string, pattern string, handler http.HandlerFunc)
	Method(method string, pattern string, handler http.Handler)
}
