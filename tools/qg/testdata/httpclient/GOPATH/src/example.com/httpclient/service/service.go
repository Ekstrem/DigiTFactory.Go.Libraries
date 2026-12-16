package service

import "net/http"

type Holder struct {
	Client *http.Client
}

func Use(client *http.Client) *http.Client {
	return client
}

func ValueLiteral() http.Client {
	return http.Client{} // want `QG-609`
}

func PointerLiteral() *http.Client {
	return &http.Client{} // want `QG-609`
}

func NewClient() *http.Client {
	return new(http.Client) // want `QG-609`
}

func PointerSliceLiteral() []*http.Client {
	return []*http.Client{{}} // want `QG-609`
}

func ConversionOnly() *http.Client {
	return (*http.Client)(nil)
}
