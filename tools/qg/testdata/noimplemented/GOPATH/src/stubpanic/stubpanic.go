package stubpanic

import (
	"errors"
	"fmt"
)

type DomainError string

func (e DomainError) Error() string { return string(e) }

const stubMessage = "Not Implemented"

func PanicTODO() { panic("TODO: implement order validation") } // want "QG-603.*stub"

func PanicNotImplemented() { panic("not implemented") } // want "QG-603.*stub"

func PanicUnimplementedCaseInsensitive() { panic("UNIMPLEMENTED") } // want "QG-603.*stub"

func PanicThroughConstant() { panic(stubMessage) } // want "QG-603.*stub"

func PanicConcatenatedConstant() { panic("not " + "implemented") } // want "QG-603.*stub"

func PanicThroughLocalConstant() {
	const message = "todo later"
	panic(message) // want "QG-603.*stub"
}

func OrdinaryPanic() { panic("order invariant violated") }

func DomainErrorPanic(err error) { panic(err) }

func ErrorValuePanic() { panic(errors.New("not implemented")) }

func TypedDomainErrorPanic() { panic(DomainError("domain rule violated")) }

func DynamicStringPanic(reason string) { panic(fmt.Sprintf("TODO: %s", reason)) }

func ShadowedPanic() {
	panic := func(string) {}
	panic("TODO: not the builtin")
}

func ReturnNotImplemented() error {
	// Returned error literals are out of scope for this panic-only QG-603 subset.
	return errors.New("not implemented")
}
