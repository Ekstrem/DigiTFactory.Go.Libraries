package after

import "time"

func Retry(items []int) {
	for range items {
		<-time.After(time.Millisecond) // want `QG-613.*time.After`
	}
}
