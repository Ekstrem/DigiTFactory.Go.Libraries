package testskip

import "example.com/svc/internal/application"

type TestReadModel struct {
	Version int
	Service application.Service
}
