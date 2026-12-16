package rejected

import (
	"iter"
	"slices"
)

type Service struct {
	items []int
}

func DirectReturn(seq iter.Seq[int]) []int {
	return slices.Collect(seq)
}

func AppendAssignment(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	items = append(items, 1)
	return len(items)
}

func ElementAssignment(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	items[0] = 1
	return len(items)
}

func ElementIncrement(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	items[0]++
	return len(items)
}

func SortMutation(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	slices.Sort(items)
	return len(items)
}

func SortFuncMutation(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	slices.SortFunc(items, func(a, b int) int { return a - b })
	return len(items)
}

func ReverseMutation(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	slices.Reverse(items)
	return len(items)
}

func ClearMutation(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	clear(items)
	return len(items)
}

func Reassigned(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	items = []int{1}
	return len(items)
}

func AliasUse(seq iter.Seq[int]) int {
	items := slices.Collect(seq)
	alias := items
	return len(alias)
}

func ReturnOnly(seq iter.Seq[int]) []int {
	items := slices.Collect(seq)
	return items
}

func FieldUse(seq iter.Seq[int]) int {
	service := Service{}
	service.items = slices.Collect(seq)
	return len(service.items)
}

func NonParameterArgument(arg iter.Seq[int]) int {
	seq := arg
	items := slices.Collect(seq)
	return len(items)
}

func AssignmentNotDeclaration(seq iter.Seq[int]) int {
	var items []int
	items = slices.Collect(seq)
	return len(items)
}
