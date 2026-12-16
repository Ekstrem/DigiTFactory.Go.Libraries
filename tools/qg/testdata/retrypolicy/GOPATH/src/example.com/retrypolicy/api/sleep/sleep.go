package sleep

import "time"

func Retry() {
	for i := 0; i < 3; i++ {
		time.Sleep(time.Millisecond) // want `QG-613.*time.Sleep`
	}
}
