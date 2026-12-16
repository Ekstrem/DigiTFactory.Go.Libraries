package skipped

import (
	"iter"
	"slices"
)

func TestOnly(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	return len(items)
}
