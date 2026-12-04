package slo

import "time"

// unixTime interprets sec as unix milliseconds, matching Sample.AtUnixMs.
func unixTime(sec int64) time.Time {
	return time.UnixMilli(sec).UTC()
}
