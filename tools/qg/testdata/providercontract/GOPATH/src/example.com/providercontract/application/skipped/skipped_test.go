package skipped

import "example.com/providercontract/support"

type TestCaller struct{}

func (c *TestCaller) Call(provider support.Provider) error {
	return provider.GetAggregate()
}
