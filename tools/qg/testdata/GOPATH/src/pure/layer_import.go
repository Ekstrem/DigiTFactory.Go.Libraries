package pure

import (
	"example.com/orders/infrastructure"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type Layered struct{} // want "QG-024.*forbidden infrastructure.*example.com/orders/infrastructure"

func (Layered) IsSatisfiedBy(*result.OperationData) bool { return infrastructure.Probe() }
func (Layered) Reason() string                           { return "layered" }
func (Layered) DomainResult() result.DomainOperationResult {
	return result.Exception
}
