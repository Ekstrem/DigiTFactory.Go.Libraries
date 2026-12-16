package lookalike

import (
	realiter "iter"

	"example.com/lookalike/iter"
	"example.com/lookalike/slices"
)

func LookalikeParameter(seq iter.Seq[int]) int {
	items := slices.Collect[int](seq)
	return len(items)
}

func LookalikeCollect(seq realiter.Seq[int]) int {
	items := slices.Collect[int](seq)
	return len(items)
}

type DefinedSeq realiter.Seq[int]

func DefinedParameter(seq DefinedSeq) int {
	items := slices.Collect(realiter.Seq[int](seq))
	return len(items)
}
