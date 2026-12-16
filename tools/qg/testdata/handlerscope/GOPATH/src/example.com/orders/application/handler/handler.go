package handler

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

func Raw() *result.AggregateResult {
	return result.NewAggregateResultSuccess(nil, nil) // want "QG-203/QG-213 subset.*result.NewAggregateResultSuccess"
}
