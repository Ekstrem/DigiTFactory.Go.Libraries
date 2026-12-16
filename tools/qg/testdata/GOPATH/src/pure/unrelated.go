package pure

import "net/http"

// Infrastructure used by an unrelated declaration must not taint Stateless.
func UnrelatedHTTPMethod() string { return http.MethodGet }
