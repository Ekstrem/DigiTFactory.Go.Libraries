package alias

import clock "time"

func Retry(items []int) {
	for i := 0; i < 3; i++ {
		clock.Sleep(time.Millisecond) // want `QG-613.*time.Sleep`
	}
	for range items {
		<-clock.After(time.Millisecond) // want `QG-613.*time.After`
	}
}
