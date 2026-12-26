package command

import (
	"fmt"
	"time"
)

// refuseNegative refuses a negative flag value that would otherwise be left
// out of the request, so the command does not succeed without it. accepted
// says what to give instead.
func refuseNegative[T int | float64 | time.Duration](flag string, value T, accepted string) error {
	if value < 0 {
		return fmt.Errorf("%s %v is negative; %s", flag, value, accepted)
	}
	return nil
}
