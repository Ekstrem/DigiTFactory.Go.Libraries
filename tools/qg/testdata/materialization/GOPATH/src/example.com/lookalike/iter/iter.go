package iter

type Seq[T any] func(func(T) bool)
