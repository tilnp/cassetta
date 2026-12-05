package clean

import . "unicode"

// Local names that shadow a dot-imported function are not that function.
type Title struct{}

func g(xs []int, v any, To int) int {
	ToUpper := 1
	var ToLower = 2
	for _, ToTitle := range xs {
		ToUpper += ToTitle
	}
	switch SimpleFold := v.(type) {
	case int:
		ToLower += SimpleFold
	}
	_ = Title{}
	_ = IsUpper('A')
	return ToUpper + ToLower + To
}
