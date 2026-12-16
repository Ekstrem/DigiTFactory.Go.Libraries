package eventversionskip

func TestOnly(repo Repository) int64 {
	count := repo.GetEventCount()
	return count + 1
}
