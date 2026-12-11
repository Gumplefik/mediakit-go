package video

import (
	"strconv"
	"strings"
)

// Size stands in for CGSize.
type Size struct{ Width, Height float64 }

// copyDimension takes a snapshot of an optional width or height.
// port: Swift and Dart copy optional integers by value.
func copyDimension[T int | int64](value *T) *T {
	if value == nil {
		return nil
	}
	dimension := *value
	return &dimension
}

// cgFloatDescription is what Swift string interpolation prints for a CGFloat:
// whole numbers keep a ".0" (64 prints "64.0").
//
// port: Go's shortest float format plus the ".0"; the two differ only in
// where they switch to exponent notation (Swift from 2^53, Go from 1e21),
// which no video size reaches.
func cgFloatDescription(f float64) string {
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if strings.ContainsAny(s, ".eIN") {
		return s
	}
	return s + ".0"
}
