package renewal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Money here is the Philippine peso, held as a whole number of centavos in an
// int64. Every amount in this tool — a gross-sales figure, a fee, a tax, a
// surcharge — is centavos, and the arithmetic never touches a binary float,
// because a float cannot hold 0.10 exactly and a business tax worked out in
// floats drifts by a centavo in a way an owner reconciling against a city-hall
// assessment would not forgive.
//
// A rate is held as parts per million (ppm): 0.375% is 3_750 ppm, 0.5% is
// 5_000, 1% is 10_000, 2% is 20_000, 25% is 250_000. An integer rate keeps the
// whole calculation in integers; a tax is centavos * ppm / 1_000_000, rounded
// half-up to the centavo. Rates below a thousandth of a per cent are not a
// thing a revenue ordinance states, so ppm loses no real precision.
type Centavos int64

// MaxPesos caps any single amount at one hundred billion pesos. That is far
// above any micro, small or medium establishment's gross, and it keeps
// centavos * ppm inside int64 (1e13 centavos * 250_000 ppm = 2.5e18, under the
// 9.2e18 ceiling) so no multiplication can silently overflow.
const MaxPesos = 100_000_000_000

// maxCentavos is MaxPesos expressed in centavos.
const maxCentavos = Centavos(MaxPesos) * 100

// Pesos returns the amount as a float for display only. It is never used in
// arithmetic; callers that add money add Centavos.
func (c Centavos) Pesos() float64 { return float64(c) / 100 }

// String renders the amount with international (groups-of-three) thousands
// separators and exactly two decimal places: 1234567 centavos -> "12,345.67".
// This is the one format the tool writes into an input, and ParsePesos accepts
// it back unchanged, so a pre-filled or edited figure round-trips.
func (c Centavos) String() string {
	neg := c < 0
	n := int64(c)
	if neg {
		n = -n
	}
	whole := n / 100
	frac := n % 100
	s := strconv.FormatInt(whole, 10)
	// group the integer part in threes from the right
	var grouped strings.Builder
	lead := len(s) % 3
	if lead == 0 {
		lead = 3
	}
	grouped.WriteString(s[:lead])
	for i := lead; i < len(s); i += 3 {
		grouped.WriteByte(',')
		grouped.WriteString(s[i : i+3])
	}
	out := fmt.Sprintf("%s.%02d", grouped.String(), frac)
	if neg {
		return "-" + out
	}
	return out
}

// MarshalJSON writes an amount as its formatted string ("1,234.56"), the one
// representation the whole tool uses, so a figure the server sends into a form
// field reads back through ParsePesos unchanged (the round-trip the catalog's
// comma bugs all broke).
func (c Centavos) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

// UnmarshalJSON accepts the formatted string, and also a bare integer number of
// centavos, so a data file written either way still loads.
func (c *Centavos) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		parsed, err := ParsePesos(s)
		if err != nil {
			return err
		}
		*c = parsed
		return nil
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil {
		return fmt.Errorf("could not read an amount from %s", string(raw))
	}
	*c = Centavos(n)
	return nil
}

var (
	// international grouping: 100 or 1,000 or 12,345,678
	reIntlGroup = regexp.MustCompile(`^\d{1,3}(,\d{3})*$`)
	// Indian grouping: 1,00,000 — a final group of three, every earlier group
	// of two. Accepted because the brief's test set includes it, though a
	// Philippine ordinance uses international grouping.
	reIndianGroup = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}$`)
	rePlainInt    = regexp.MustCompile(`^\d+$`)
)

// ParsePesos reads a peso amount a person typed and returns whole centavos.
//
// It is deliberately strict about commas, because the silent corruptions that
// have bitten this catalog all came from a loose parser: "1,5" read as 15,
// "80,50" read as 8,050, a stripped comma turning "1,00,00" into 10,000. A
// comma is accepted only as a well-formed thousands separator — international
// (100,000) or Indian (1,00,000) grouping — and a comma used as a decimal
// point, or a group of the wrong length, is refused with a message naming what
// was typed. The decimal point is a dot, and at most two decimal places are
// allowed, because a third would be a fraction of a centavo that does not
// exist.
func ParsePesos(raw string) (Centavos, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	// strip a leading currency mark the person may have typed
	for _, p := range []string{"PHP", "php", "Php", "₱", "P", "p"} {
		if strings.HasPrefix(s, p) {
			s = strings.TrimSpace(s[len(p):])
			break
		}
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimSpace(s[1:])
	}
	if s == "" {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}

	dotCount := strings.Count(s, ".")
	if dotCount > 1 {
		return 0, fmt.Errorf("%q has more than one decimal point", raw)
	}
	intPart, fracPart := s, ""
	if dotCount == 1 {
		i := strings.IndexByte(s, '.')
		intPart, fracPart = s[:i], s[i+1:]
	}
	if intPart == "" {
		intPart = "0" // ".50" means fifty centavos
	}

	// The integer part must be a bare run of digits, or a validly grouped one.
	// Anything else — a comma where a decimal belongs, a group of two in the
	// middle of international grouping, a stray separator — is refused rather
	// than scrubbed into a different number.
	switch {
	case rePlainInt.MatchString(intPart):
	case reIntlGroup.MatchString(intPart):
	case reIndianGroup.MatchString(intPart):
	default:
		return 0, fmt.Errorf("%q is not a plain number: write it as 100000 or 100,000 (or Indian 1,00,000), with a dot for any centavos", raw)
	}
	digits := strings.ReplaceAll(intPart, ",", "")

	if !rePlainInt.MatchString(fracPart) && fracPart != "" {
		return 0, fmt.Errorf("%q has something that is not a digit after the decimal point", raw)
	}
	if len(fracPart) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places; centavos stop at two", raw)
	}
	for len(fracPart) < 2 {
		fracPart += "0"
	}

	whole, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is too large an amount", raw)
	}
	frac, _ := strconv.ParseInt(fracPart, 10, 64)
	if whole > MaxPesos {
		return 0, fmt.Errorf("%s is larger than this tool handles (%s pesos)", raw, Centavos(maxCentavos).String())
	}
	cents := Centavos(whole*100 + frac)
	if neg {
		cents = -cents
	}
	return cents, nil
}

// applyRate returns base * ppm / 1_000_000, rounded half-up to the centavo. It
// is the one multiplication that turns a gross figure and a rate into a tax,
// and it is integer throughout. A negative base or rate is treated as zero,
// because nothing in this tool means a negative tax.
func applyRate(base Centavos, ppm int64) Centavos {
	if base <= 0 || ppm <= 0 {
		return 0
	}
	// base (<=1e15) * ppm (<=1e6) <= 1e21 would overflow int64, so the cap in
	// ParsePesos and in rate validation keeps both inside range; guard anyway.
	// base can be as large as 1e13 centavos and ppm as large as 1e6, so the
	// product can exceed int64; big.Int keeps it exact. This is not a hot path
	// — a handful of rate lines per estimate — so the allocation is cheap
	// insurance against a silent overflow in money arithmetic.
	num := new(big.Int).Mul(big.NewInt(int64(base)), big.NewInt(ppm))
	num.Add(num, big.NewInt(500_000)) // half-up
	num.Div(num, big.NewInt(1_000_000))
	return Centavos(num.Int64())
}
