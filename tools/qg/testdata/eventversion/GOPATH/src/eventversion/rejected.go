package eventversion

func RejectedLocalVersion(repo Repository) (int64, error) {
	count, err := repo.GetEventCount()
	if err != nil {
		return 0, err
	}
	version := count + 1 // want "QG-312.*QG-705"
	return version, nil
}

func RejectedDirectVersion(repo SingleRepository) int64 {
	return repo.GetEventCount() + 1 // want "QG-312.*QG-705"
}

func RejectedConcreteLocal(repo ConcreteRepository) (int64, error) {
	count, err := repo.GetEventCount()
	if err != nil {
		return 0, err
	}
	return count + 1, nil // want "QG-312.*QG-705"
}

func RejectedVarDerivation(repo SingleRepository) int64 {
	var count = repo.GetEventCount()
	var version = count + 1 // want "QG-312.*QG-705"
	return version
}

func RejectedLocalAlias(repo Repository) (int64, error) {
	count, err := repo.GetEventCount()
	if err != nil {
		return 0, err
	}
	current := count
	return current + 1, nil // want "QG-312.*QG-705"
}

func RejectedReversedOperands(repo SingleRepository) int64 {
	count := repo.GetEventCount()
	return 1 + count // want "QG-312.*QG-705"
}

func RejectedVarMultiReturn(repo Repository) (int64, error) {
	var count, err = repo.GetEventCount()
	if err != nil {
		return 0, err
	}
	return count + 1, nil // want "QG-312.*QG-705"
}

func RejectedSingleLocal(repo SingleRepository) int64 {
	count := repo.GetEventCount()
	version := count + 1 // want "QG-312.*QG-705"
	return version
}
