package iterfixture

import (
	"iter"
	"slices"
)

func Materialized(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	return len(items)
}
