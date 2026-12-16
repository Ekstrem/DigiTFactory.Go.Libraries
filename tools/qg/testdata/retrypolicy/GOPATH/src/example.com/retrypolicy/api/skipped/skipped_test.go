package skipped

import "time"

func RetryFromTest() {
	for {
		time.Sleep(time.Millisecond)
		break
	}
}
