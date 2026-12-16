package pure

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type CrossFile struct{} // want "QG-024.*forbidden infrastructure.*net/http"

func (CrossFile) IsSatisfiedBy(*result.OperationData) bool { return true }
func (CrossFile) Reason() string                           { return "cross-file" }
