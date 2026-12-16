package after

import "time"

func Retry(items []int) {
	for range items {
		<-time.After(time.Second) // want `QG-613.*time.After`
	}
}
