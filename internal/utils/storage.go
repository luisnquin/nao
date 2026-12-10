package utils

import "fmt"

const (
	MB = 1 << 20
	GB = 1 << 30
	KB = 1 << 10
)

func SizeToStorageUnits[T int64 | int | float64](n T) string {
	switch {
	case n > GB:
		return fmt.Sprintf("%.2f%s", float64(n)/GB, "GB")

	case n > MB:
		return fmt.Sprintf("%.2f%s", float64(n)/MB, "MB")

	case n < KB:
		return fmt.Sprintf("%vB", n)

	default:
		return fmt.Sprintf("%.2f%s", float64(n)/KB, "KB")
	}
}
