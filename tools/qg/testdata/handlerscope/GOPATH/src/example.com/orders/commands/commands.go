package commands

import . "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

func Raw() *AggregateResult {
	return NewAggregateResultSuccess(nil, nil) // want "QG-203/QG-213 subset.*result.NewAggregateResultSuccess"
}
