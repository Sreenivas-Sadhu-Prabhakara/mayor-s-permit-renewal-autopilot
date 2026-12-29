package renewal

import (
	"strings"
	"testing"
)

// Each hand calculation below is worked in the comment, then asserted in
// centavos, so a drift of a single centavo fails the test.

func TestContractorRateIsTheCodeCeilingOnTheTopBracket(t *testing.T) {
	// 0.5% of ₱1,500,000 = ₱7,500.00
	tax, rule := lineTax(RevenueLine{Class: ClassContractor, Gross: 150_000_000})
	if tax != 750_000 {
		t.Fatalf("0.5%% of 1,500,000 = %s, want 7,500.00", tax)
	}
	if !strings.Contains(rule, "0.5%") || !strings.Contains(rule, "s.143(e)") {
		t.Fatalf("the rule must name the ceiling and section: %q", rule)
	}
}

func TestRetailerGraduatedSplitsAtFourHundredThousand(t *testing.T) {
	// 2% on the first ₱400,000 = ₱8,000; 1% on the next ₱600,000 = ₱6,000; total ₱14,000.
	tax, rule := lineTax(RevenueLine{Class: ClassRetailer, Gross: 100_000_000})
	if tax != 1_400_000 {
		t.Fatalf("retailer graduated on 1,000,000 = %s, want 14,000.00", tax)
	}
	if !strings.Contains(rule, "s.143(d)") {
		t.Fatalf("rule must cite s.143(d): %q", rule)
	}
	// Exactly at the step: 2% of ₱400,000 = ₱8,000, nothing in the 1% band.
	at, _ := lineTax(RevenueLine{Class: ClassRetailer, Gross: 40_000_000})
	if at != 800_000 {
		t.Fatalf("retailer at exactly 400,000 = %s, want 8,000.00", at)
	}
}

func TestOwnerEnteredRateWinsOverTheCeiling(t *testing.T) {
	// 0.8% of ₱1,000,000 = ₱8,000, and the rule says it was the owner's rate.
	tax, rule := lineTax(RevenueLine{Class: ClassContractor, Gross: 100_000_000, RatePPM: 8_000})
	if tax != 800_000 {
		t.Fatalf("0.8%% of 1,000,000 = %s, want 8,000.00", tax)
	}
	if !strings.Contains(rule, "your ordinance rate") || !strings.Contains(rule, "0.8%") {
		t.Fatalf("rule must mark the owner's own rate: %q", rule)
	}
}

func TestExporterEssentialHalvesTheRate(t *testing.T) {
	// 0.5% of ₱1,500,000 = ₱7,500, halved = ₱3,750.
	tax, rule := lineTax(RevenueLine{Class: ClassContractor, Gross: 150_000_000, Halved: true})
	if tax != 375_000 {
		t.Fatalf("halved 0.5%% of 1,500,000 = %s, want 3,750.00", tax)
	}
	if !strings.Contains(rule, "s.143(c)") {
		t.Fatalf("rule must cite s.143(c): %q", rule)
	}
}

func TestCityAddOnAddsUpToFiftyPercent(t *testing.T) {
	in := EstimateInput{
		Revenue:   []RevenueLine{{Class: ClassContractor, Gross: 150_000_000}},
		CityAddOn: true,
		Confirmed: true,
	}
	est, err := ComputeEstimate(in, true, DefaultLateRates())
	if err != nil {
		t.Fatal(err)
	}
	// business tax ₱7,500; +50% = ₱3,750; total ₱11,250
	if est.BusinessTax != 750_000 || est.CityAddOn != 375_000 || est.BusinessTaxTotal != 1_125_000 {
		t.Fatalf("tax %s + add-on %s = %s, want 7,500 + 3,750 = 11,250",
			est.BusinessTax, est.CityAddOn, est.BusinessTaxTotal)
	}
}

func TestEstimateIsDraftUntilRatesAreConfirmed(t *testing.T) {
	in := EstimateInput{Revenue: []RevenueLine{{Class: ClassContractor, Gross: 150_000_000}}}
	draft, _ := ComputeEstimate(in, true, DefaultLateRates())
	if !draft.Draft {
		t.Fatal("an estimate with unconfirmed rates must be a DRAFT")
	}
	if len(draft.Notes) == 0 || !strings.Contains(draft.Notes[0], "DRAFT") {
		t.Fatalf("the first note on an unconfirmed estimate must say DRAFT: %v", draft.Notes)
	}
	in.Confirmed = true
	ok, _ := ComputeEstimate(in, true, DefaultLateRates())
	if ok.Draft {
		t.Fatal("confirming the rates must clear the DRAFT stamp")
	}
	if len(ok.Notes) == 0 || strings.Contains(ok.Notes[0], "DRAFT") {
		t.Fatalf("a confirmed estimate must not be stamped DRAFT: %v", ok.Notes)
	}
	// Even confirmed, it is still called an estimate, never a bill.
	if !strings.Contains(strings.ToLower(ok.Notes[0]), "estimate") {
		t.Fatalf("a confirmed estimate must still read as an estimate: %v", ok.Notes)
	}
}

func TestLateChargeAddsSurchargeAndInterestOnTheSubtotal(t *testing.T) {
	in := EstimateInput{
		Revenue:   []RevenueLine{{Class: ClassOther, Gross: 50_000_000, RatePPM: 20_000}}, // 2% of 500,000 = 10,000
		Confirmed: true,
		DueOn:     MustParseDate("2027-01-20"),
		PaidOn:    MustParseDate("2027-02-15"),
	}
	est, err := ComputeEstimate(in, true, DefaultLateRates())
	if err != nil {
		t.Fatal(err)
	}
	// subtotal ₱10,000. One month late. surcharge 25% = ₱2,500.
	// interest 2% of (10,000 + 2,500) = ₱250. late total ₱2,750. grand total ₱12,750.
	if est.Subtotal != 1_000_000 {
		t.Fatalf("subtotal = %s, want 10,000.00", est.Subtotal)
	}
	if est.Late.Surcharge != 250_000 || est.Late.Interest != 25_000 {
		t.Fatalf("surcharge %s + interest %s, want 2,500.00 + 250.00", est.Late.Surcharge, est.Late.Interest)
	}
	if est.Total != 1_275_000 {
		t.Fatalf("grand total = %s, want 12,750.00", est.Total)
	}
	if est.Late.MonthsLate != 1 {
		t.Fatalf("Jan 20 to Feb 15 is one month (fraction counts whole), got %d", est.Late.MonthsLate)
	}
}

func TestLateInterestIsCappedAtThirtySixMonths(t *testing.T) {
	late, err := LateChargeOn(1_000_000, MustParseDate("2020-01-20"), MustParseDate("2027-01-20"), DefaultLateRates())
	if err != nil {
		t.Fatal(err)
	}
	if !late.Capped || late.InterestMonths != 36 {
		t.Fatalf("seven years late must cap interest at 36 months, got capped=%v months=%d", late.Capped, late.InterestMonths)
	}
}

func TestBarangayOnlyForAVerySmallRetailer(t *testing.T) {
	// ₱40,000 gross in a city (limit ₱50,000): barangay tax 1% = ₱400.
	in := EstimateInput{
		Revenue:      []RevenueLine{{Class: ClassRetailer, Gross: 4_000_000}},
		BarangayOnly: true,
		Confirmed:    true,
	}
	est, _ := ComputeEstimate(in, true, DefaultLateRates())
	if !est.Barangay || est.BusinessTax != 40_000 {
		t.Fatalf("barangay 1%% of 40,000 = %s, want 400.00 with Barangay=true", est.BusinessTax)
	}
	if len(est.Warnings) != 0 {
		t.Fatalf("40,000 is within the city threshold, no warning expected: %v", est.Warnings)
	}
	// ₱60,000 in a city is over the ₱50,000 threshold → must warn.
	over := EstimateInput{Revenue: []RevenueLine{{Class: ClassRetailer, Gross: 6_000_000}}, BarangayOnly: true, Confirmed: true}
	estOver, _ := ComputeEstimate(over, true, DefaultLateRates())
	if len(estOver.Warnings) == 0 {
		t.Fatal("gross over the barangay-only threshold must warn that the city tax likely applies")
	}
}

func TestAnAmountThatRoundsBelowACentavoIsFlaggedNotSilentlyZero(t *testing.T) {
	// ₱0.50 at 0.5% = 0.0025 centavos → rounds to ₱0.00. With gross entered,
	// this must raise a warning, not read as "no tax due".
	in := EstimateInput{Revenue: []RevenueLine{{Class: ClassContractor, Gross: 50}}, Confirmed: true}
	est, _ := ComputeEstimate(in, true, DefaultLateRates())
	if est.BusinessTax != 0 {
		t.Fatalf("expected the sub-centavo tax to round to 0, got %s", est.BusinessTax)
	}
	found := false
	for _, w := range est.Warnings {
		if strings.Contains(w, "₱0.00") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a zero tax on a non-zero gross must be flagged, warnings: %v", est.Warnings)
	}
}

func TestPctPPMRendersRatesReadably(t *testing.T) {
	cases := map[int64]string{5_000: "0.5%", 3_750: "0.375%", 10_000: "1%", 20_000: "2%", 250_000: "25%"}
	for ppm, want := range cases {
		if got := pctPPM(ppm); got != want {
			t.Errorf("pctPPM(%d) = %q, want %q", ppm, got, want)
		}
	}
}
