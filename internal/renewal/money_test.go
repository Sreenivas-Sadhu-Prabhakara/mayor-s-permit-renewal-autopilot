package renewal

import "testing"

func TestParsePesosAcceptsPlainAndGroupedNumbers(t *testing.T) {
	cases := []struct {
		in   string
		want Centavos
	}{
		{"", 0},
		{"0", 0},
		{"100000", 10_000_000},
		{"100,000", 10_000_000},       // international grouping
		{"100,000.00", 10_000_000},    // round-trip of our own format
		{"1,00,000", 10_000_000},      // Indian grouping
		{"1,234,567.89", 123_456_789}, // international, with centavos
		{"12,34,567", 123_456_700},    // Indian grouping
		{"1500000.50", 150_000_050},   // plain with centavos
		{".50", 50},                   // leading dot
		{"₱1,500.00", 150_000},        // peso sign stripped
		{"PHP 2,000", 200_000},        // currency word stripped
		{"P 750.25", 75_025},          // single P stripped
	}
	for _, c := range cases {
		got, err := ParsePesos(c.in)
		if err != nil {
			t.Errorf("ParsePesos(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePesos(%q) = %d centavos, want %d", c.in, got, c.want)
		}
	}
}

func TestParsePesosRefusesMalformedCommasRatherThanScrubbingThem(t *testing.T) {
	bad := []string{
		"1,5",             // would wrongly become 15 under a comma-stripping parser
		"80,50",           // would wrongly become 8,050
		"1,00,00",         // Indian grouping with a short final group
		"1,0000",          // group of four
		"12,34,5",         // ragged groups
		"100,00",          // international grouping with a short group
		"1,5,000",         // a two-digit group where international wants three
		"10.5.0",          // two decimal points
		"1000.999",        // three decimal places
		"1,000.ab",        // non-digit in the decimal part
		"abc",             // not a number
		"100000000000000", // over the cap
	}
	for _, in := range bad {
		if got, err := ParsePesos(in); err == nil {
			t.Errorf("ParsePesos(%q) should have been refused, got %d centavos", in, got)
		}
	}
}

func TestParsePesosDecimalCommaIsRefused(t *testing.T) {
	// In some locales a comma is the decimal mark. This tool uses a dot, and
	// must never read "80,50" as eighty pesos fifty — it is refused above. Here
	// we assert the whole-number-with-decimal-comma shape is refused too.
	if _, err := ParsePesos("1500,75"); err == nil {
		t.Fatal("ParsePesos(\"1500,75\") must be refused, not read as a decimal comma")
	}
}

func TestCentavosStringRoundTripsThroughTheParser(t *testing.T) {
	for _, c := range []Centavos{0, 1, 50, 100, 99_99, 10_000_000, 123_456_789, 1_000_000_000_00} {
		s := c.String()
		back, err := ParsePesos(s)
		if err != nil {
			t.Fatalf("%d centavos formatted to %q, which the parser then rejected: %v", c, s, err)
		}
		if back != c {
			t.Fatalf("round trip lost value: %d -> %q -> %d", c, s, back)
		}
	}
}

func TestCentavosStringGroupsAndPadsCentavos(t *testing.T) {
	cases := map[Centavos]string{
		0:           "0.00",
		5:           "0.05",
		50:          "0.50",
		100:         "1.00",
		123_456_789: "1,234,567.89",
		-150_000:    "-1,500.00",
	}
	for c, want := range cases {
		if got := c.String(); got != want {
			t.Errorf("Centavos(%d).String() = %q, want %q", int64(c), got, want)
		}
	}
}

func TestApplyRateRoundsHalfUpAndNeverSilentlyZeroesRealMoney(t *testing.T) {
	// 0.5% (5_000 ppm) of 1,000.00 = 5.00
	if got := applyRate(100_000, 5_000); got != 500 {
		t.Errorf("0.5%% of 1,000.00 = %s, want 5.00", got)
	}
	// 2% (20_000 ppm) of 400,000.00 = 8,000.00
	if got := applyRate(40_000_000, 20_000); got != 800_000 {
		t.Errorf("2%% of 400,000.00 = %s, want 8,000.00", got)
	}
	// Half-up: 1 ppm of 1.50 = 0.0000015 pesos = rounds to 0; but 500_000 ppm
	// (50%) of 1 centavo = 0.5 centavo rounds up to 1, never silently to 0.
	if got := applyRate(1, 500_000); got != 1 {
		t.Errorf("50%% of 0.01 should round half-up to 0.01, got %s", got)
	}
	// A genuinely sub-centavo amount does round to zero — that is correct — but
	// the fee engine flags when rounding is the reason a figure reads nil.
	if got := applyRate(1, 100); got != 0 {
		t.Errorf("0.01%% of 0.01 is below a centavo, got %s", got)
	}
}

func TestApplyRateDoesNotOverflowAtTheCap(t *testing.T) {
	// 2% of the maximum gross must be exact, not wrapped negative.
	got := applyRate(maxCentavos, 20_000)
	want := Centavos(maxCentavos) * 2 / 100
	if got != want {
		t.Fatalf("2%% of the cap = %s, want %s (overflow?)", got, want)
	}
	if got < 0 {
		t.Fatal("rate of the cap went negative — int64 overflow")
	}
}
