package sleep

import "time"

func Retry() {
	for i := 0; i < 2; i++ {
		time.Sleep(time.Second) // want `QG-613.*time.Sleep`
	}
}
