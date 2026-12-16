package accepted

import "time"

func Run(items []int) {
	for i := 0; i < 3; i++ {
		_ = i
	}
	for range items {
		_ = items
	}
	time.Sleep(time.Millisecond)
	<-time.After(time.Millisecond)
}
