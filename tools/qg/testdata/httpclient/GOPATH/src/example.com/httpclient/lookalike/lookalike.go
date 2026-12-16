package lookalike

import "example.com/lookalike/http"

func Value() http.Client {
	return http.Client{}
}

func Pointer() *http.Client {
	return &http.Client{}
}

func New() *http.Client {
	return new(http.Client)
}

func Ref(client *http.Client) *http.Client {
	return client
}

type Holder struct {
	Client http.Client
}
