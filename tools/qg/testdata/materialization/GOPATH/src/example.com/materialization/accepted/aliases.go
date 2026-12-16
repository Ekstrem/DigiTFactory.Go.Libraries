package accepted

import (
	iterator "iter"
	slicelib "slices"
)

type IntSeq = iterator.Seq[int]

func AliasTypeAndImport(seq IntSeq) int {
	items := slicelib.Collect(seq) // want `QG-616`
	return len(items)
}

func AliasParens(seq iterator.Seq[int]) int {
	items := (slicelib.Collect((seq))) // want `QG-616`
	return len(items)
}
