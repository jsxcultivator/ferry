package fsx

import "strings"

// naturalLess compares two names the way humans expect a file listing to
// read: case-insensitive, with runs of digits compared numerically so
// "file_2" sorts before "file_10". Ties (after folding case) fall back to
// a byte-wise comparison of the original strings so the result is a total
// order and sort.SliceStable gives a fully deterministic, reproducible
// listing regardless of input order.
func naturalLess(a, b string) bool {
	if c := naturalCompareFold(a, b); c != 0 {
		return c < 0
	}
	return a < b
}

// naturalCompareFold returns -1, 0, or 1 comparing a and b case-insensitively
// with numeric runs compared by value.
func naturalCompareFold(a, b string) int {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		ca, cb := a[i], b[j]
		da, db := isDigit(ca), isDigit(cb)
		if da && db {
			// Compare numeric runs by value (ignoring leading zeros),
			// then by length (more leading zeros sorts first), matching
			// common natural-sort conventions.
			starti, startj := i, j
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			numA := strings.TrimLeft(a[starti:i], "0")
			numB := strings.TrimLeft(b[startj:j], "0")
			if len(numA) != len(numB) {
				if len(numA) < len(numB) {
					return -1
				}
				return 1
			}
			if numA != numB {
				if numA < numB {
					return -1
				}
				return 1
			}
			// Equal numeric value: fewer leading zeros (i.e. shorter raw
			// run) sorts first.
			lenA, lenB := i-starti, j-startj
			if lenA != lenB {
				if lenA < lenB {
					return -1
				}
				return 1
			}
			continue
		}
		fa, fb := foldByte(ca), foldByte(cb)
		if fa != fb {
			if fa < fb {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	switch {
	case len(a)-i < len(b)-j:
		return -1
	case len(a)-i > len(b)-j:
		return 1
	default:
		return 0
	}
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func foldByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}
