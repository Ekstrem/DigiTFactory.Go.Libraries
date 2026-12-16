package tacticalpatterns

type AnemicModel interface{}

func Commit[T any](aggregate T, model T, command any) any {
	return nil
}
