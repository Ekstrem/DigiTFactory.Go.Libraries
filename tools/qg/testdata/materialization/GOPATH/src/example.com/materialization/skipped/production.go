package skipped

import (
	"iter"
	"slices"
)

func ProductionDirect(seq iter.Seq[int]) []int {
	return slices.Collect(seq)
}
