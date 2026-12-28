package cane

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Every figure in this package is an exact integer: money in paise, weight in
// whole kilograms, a price in paise per quintal, a sugar recovery in hundredths
// of a per cent (10.25% is 1025) and an interest rate in basis points (15% is
// 1500). Nothing is ever held in a binary float.

// KgPerQuintal: cane prices are notified in rupees per quintal of 100 kg.
const KgPerQuintal = 100

// Bounds that keep every product well inside int64.
const (
	MaxKg     = 200_000           // 200 tonnes on one ticket: far beyond any cane vehicle
	MaxPrice  = 10_000_000        // ₹1,00,000 a quintal, in paise
	MaxAmount = 1_000_000_000_000 // ₹1,000 crore, in paise
)

// ParseDecimal reads a non-negative decimal written by a person ("1,250.5",
// "40") into an integer scaled by 10^places, exactly. More decimal places than
// the unit carries is refused rather than rounded, so a typed figure is never
// silently changed.
func ParseDecimal(raw string, places int) (int64, error) {
	s := strings.NewReplacer(",", "", " ", "", "₹", "").Replace(strings.TrimSpace(raw))
	if s == "" {
		return 0, errors.New("a number is needed")
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if whole == "" && (!hasPoint || frac == "") {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if len(frac) > places {
		if places == 0 {
			return 0, fmt.Errorf("%q must be a whole number", raw)
		}
		return 0, fmt.Errorf("%q has more than %d decimal places", raw, places)
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not a plain non-negative number", raw)
			}
		}
	}
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	frac += strings.Repeat("0", places-len(frac))
	v, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	return v, nil
}

// ParseRupees reads rupees into paise.
func ParseRupees(raw string) (int64, error) {
	v, err := ParseDecimal(raw, 2)
	if err != nil {
		return 0, err
	}
	if v > MaxAmount {
		return 0, fmt.Errorf("₹%s is larger than this tool accepts", raw)
	}
	return v, nil
}

// ParsePrice reads rupees per quintal into paise per quintal.
func ParsePrice(raw string) (int64, error) {
	v, err := ParseDecimal(raw, 2)
	if err != nil {
		return 0, err
	}
	if v > MaxPrice {
		return 0, fmt.Errorf("₹%s a quintal is larger than this tool accepts", raw)
	}
	return v, nil
}

// ParseKg reads a weighbridge figure in whole kilograms.
func ParseKg(raw string) (int64, error) {
	v, err := ParseDecimal(raw, 0)
	if err != nil {
		return 0, err
	}
	if v > MaxKg {
		return 0, fmt.Errorf("%s kg is more than one ticket can carry in this tool", raw)
	}
	return v, nil
}

// ParsePercent reads a percentage with up to two decimals into hundredths.
func ParsePercent(raw string) (int64, error) {
	v, err := ParseDecimal(raw, 2)
	if err != nil {
		return 0, err
	}
	if v > 10_000 {
		return 0, fmt.Errorf("%s%% is more than 100 per cent", raw)
	}
	return v, nil
}

// divRound returns n/d rounded half away from zero (d > 0).
func divRound(n, d *big.Int) int64 {
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(n, d, r)
	r.Abs(r).Mul(r, big.NewInt(2))
	if r.Cmp(d) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

// mulDiv returns a*b/c rounded half away from zero, exact for any int64 inputs.
func mulDiv(a, b, c int64) int64 {
	return divRound(new(big.Int).Mul(big.NewInt(a), big.NewInt(b)), big.NewInt(c))
}

// Amount is the value of a net weight at a price per quintal, to the paisa,
// rounded half up.
func Amount(kg, pricePerQtl int64) int64 { return mulDiv(kg, pricePerQtl, KgPerQuintal) }

// FormatRupees writes paise as Indian-grouped rupees: 123456789 → "12,34,567.89".
func FormatRupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	return fmt.Sprintf("%s%s.%02d", sign, groupIndian(paise/100), paise%100)
}

// FormatPercent writes hundredths of a per cent: 1025 → "10.25".
func FormatPercent(h int64) string { return fmt.Sprintf("%d.%02d", h/100, h%100) }

func groupIndian(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	return strings.Join(append([]string{head}, parts...), ",") + "," + tail
}

// ParseDate checks an ISO date (YYYY-MM-DD). Dates are kept as strings in that
// form so they sort and compare as plain text.
func ParseDate(raw string) (string, error) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return t.Format(time.DateOnly), nil
}

// AddDays moves a valid ISO date by n calendar days.
func AddDays(date string, n int) string {
	t, _ := time.Parse(time.DateOnly, date)
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// DaysBetween counts calendar days from a to b (positive when b is later).
func DaysBetween(a, b string) int64 {
	ta, _ := time.Parse(time.DateOnly, a)
	tb, _ := time.Parse(time.DateOnly, b)
	return int64(tb.Sub(ta).Hours() / 24)
}

// Today is the local calendar date, taken when it is asked for.
func Today() string { return time.Now().Format(time.DateOnly) }

// Key folds a name or code for matching: case, spaces and punctuation are
// ignored, so "Ram Singh", "ram  singh" and "Ram-Singh" are one grower.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
