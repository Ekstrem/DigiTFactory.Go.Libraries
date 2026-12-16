package httpclientfixture

import "net/http"

var Client = &http.Client{}

func New() *http.Client {
	return new(http.Client)
}
