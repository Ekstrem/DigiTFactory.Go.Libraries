package accepted

import (
	"iter"
	"slices"
)

type Service struct{}

func Len(seq iter.Seq[int]) int {
	items := slices.Collect(seq) // want `QG-616`
	return len(items)
}

func Index(seq iter.Seq[int]) int {
	items := slices.Collect(seq) // want `QG-616`
	return items[0]
}

func Range(seq iter.Seq[int]) int {
	items := slices.Collect(seq) // want `QG-616`
	total := 0
	for range items {
		total++
	}
	return total
}

func VarDecl(seq iter.Seq[int]) int {
	var items = slices.Collect(seq) // want `QG-616`
	return len(items)
}

func VarDeclTyped(seq iter.Seq[int]) int {
	var items []int = slices.Collect(seq) // want `QG-616`
	return len(items)
}

func Paren(seq iter.Seq[int]) int {
	items := (slices.Collect(seq)) // want `QG-616`
	return len(items)
}

func ExplicitTypeArgument(seq iter.Seq[int]) int {
	items := slices.Collect[int](seq) // want `QG-616`
	return len(items)
}

func (Service) Method(seq iter.Seq[string]) int {
	items := slices.Collect(seq) // want `QG-616`
	return len(items)
}

func Generic[T any](seq iter.Seq[T]) int {
	items := slices.Collect(seq) // want `QG-616`
	return len(items)
}
