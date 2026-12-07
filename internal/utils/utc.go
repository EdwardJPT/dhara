package utils

const (
	minUTCOffsetMinutes = -12 * 60
	maxUTCOffsetMinutes = 14 * 60
)

func ValidUTCOffset(offset *int) bool {
	return offset != nil &&
		*offset >= minUTCOffsetMinutes &&
		*offset <= maxUTCOffsetMinutes
}
