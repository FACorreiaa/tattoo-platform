package intake

import (
	"math/big"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

// The sizes a tattoo may have, in tenths of a centimetre.
const (
	minTenths = 10
	maxTenths = 2000
)

// cmNumeric is a size in centimetres as the numeric(4,1) columns hold it. ok is false
// outside 1.0 to 200.0 or with more than one decimal, which the column would round away.
// The decimals are those of the number as written (its shortest form), so no arithmetic on
// the float can drift.
func cmNumeric(v float64) (n pgtype.Numeric, ok bool) {
	whole, frac, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
	if len(frac) > 1 {
		return pgtype.Numeric{}, false
	}
	if frac == "" {
		frac = "0"
	}
	tenths, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil || tenths < minTenths || tenths > maxTenths {
		return pgtype.Numeric{}, false
	}
	return pgtype.Numeric{Int: big.NewInt(tenths), Exp: -1, Valid: true}, true
}

// cmString writes a stored size with no trailing zero ("12.5", "8"), "" for none.
func cmString(n pgtype.Numeric) string {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return ""
	}
	return strconv.FormatFloat(f.Float64, 'f', -1, 64)
}
