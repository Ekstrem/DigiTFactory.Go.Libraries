package retry

import "time"

func Do(items []int) {
	for range items {
		time.Sleep(time.Millisecond)
	}
	for range items {
		<-time.After(time.Millisecond)
	}
}
