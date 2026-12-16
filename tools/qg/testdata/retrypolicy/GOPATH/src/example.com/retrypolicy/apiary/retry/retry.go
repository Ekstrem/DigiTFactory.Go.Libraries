package retry

import "time"

func Retry() {
	for {
		time.Sleep(time.Millisecond)
		break
	}
}
