package lookalike

import faketime "example.com/retrypolicy/lookalike/time"

func Retry(items []int) {
	for i := 0; i < 3; i++ {
		faketime.Sleep()
	}
	for range items {
		faketime.After()
	}
}
