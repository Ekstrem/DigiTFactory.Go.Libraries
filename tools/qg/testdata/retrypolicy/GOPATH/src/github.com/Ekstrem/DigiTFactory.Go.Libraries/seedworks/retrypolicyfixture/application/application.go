package application

import "time"

func Retry() {
	for {
		time.Sleep(time.Millisecond)
		break
	}
}
