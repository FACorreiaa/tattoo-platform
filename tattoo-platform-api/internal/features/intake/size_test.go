package intake

import (
	"math"
	"testing"
)

func TestCmNumeric(t *testing.T) {
	for v, want := range map[float64]string{1: "1", 1.1: "1.1", 12.5: "12.5", 19.9: "19.9", 120: "120", 200: "200"} {
		n, ok := cmNumeric(v)
		if !ok || n.Exp != -1 || cmString(n) != want {
			t.Errorf("%v: %v %v, written %q; want %s", v, n, ok, cmString(n), want)
		}
	}
	for _, v := range []float64{0, 0.9, -5, 12.55, 1.000001, 200.1, 1e30, math.NaN(), math.Inf(1)} {
		if n, ok := cmNumeric(v); ok {
			t.Errorf("%v was taken as %v", v, n)
		}
	}
}
