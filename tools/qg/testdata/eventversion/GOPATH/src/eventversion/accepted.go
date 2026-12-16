package eventversion

import "log"

func AcceptedCountReport(repo Repository) int64 {
	count, err := repo.GetEventCount()
	if err != nil {
		log.Printf("event count failed: %v", err)
		return 0
	}
	log.Printf("event count: %d", count)
	if count > 100 {
		return 100
	}
	limit := count
	_ = limit
	return count
}

func AcceptedNoIncrement(repo SingleRepository) int64 {
	count := repo.GetEventCount()
	if count > 10 {
		return 10
	}
	return count
}

func AcceptedErrorOnly(repo Repository) error {
	_, err := repo.GetEventCount()
	return err
}

func AcceptedUnrelatedString(count StringRepository) string {
	value := count.GetEventCount()
	return value + "1"
}

func AcceptedDifferentMethodName(repo RenamedRepository) int64 {
	count := repo.GetEventCountValue()
	return count + 1
}

func AcceptedFunctionField(holder CounterHolder) int64 {
	count := holder.GetEventCount()
	return count + 1
}

func GetEventCount() int64 { return 1 }

func AcceptedPackageFunction() int64 {
	count := GetEventCount()
	return count + 1
}
