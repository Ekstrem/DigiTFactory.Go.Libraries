package sleep

import "time"

func Retry() {
	for {
		time.Sleep(time.Second) // want `QG-613.*time.Sleep`
		break
	}
}
