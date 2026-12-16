package skipped

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

func TestOnly() {
	_ = result.NewAggregateResultException(nil, nil, nil)
}
