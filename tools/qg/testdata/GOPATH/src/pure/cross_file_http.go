package pure

import (
	"net/http"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func (CrossFile) DomainResult() result.DomainOperationResult {
	_ = http.MethodGet
	return result.Exception
}
