package build

import "net/http"

var Value = http.Client{}

var Pointer = &http.Client{}

var Created = new(http.Client)
