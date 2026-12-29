package renewal

import (
	"strings"
	"testing"
)

func TestWriteDocumentsCSVHasAHeaderAndARowPerDocument(t *testing.T) {
	r := New()
	r.Profile.Business = "Sunrise Homestay"
	_, _ = r.Put(Document{Kind: KindMayorsPermit, Number: "BP-2027-123", ExpiresOn: MustParseDate("2027-12-31")})
	var b strings.Builder
	if err := WriteDocumentsCSV(&b, r, MustParseDate("2027-01-10")); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "Sunrise Homestay") || !strings.Contains(out, "BP-2027-123") {
		t.Fatalf("export missing the establishment or the permit number:\n%s", out)
	}
	if !strings.Contains(out, "document,office,gates permit") {
		t.Fatalf("export missing its column header:\n%s", out)
	}
}

func TestWriteEstimateCSVStampsDraftAndCarriesTheRule(t *testing.T) {
	r := New()
	in := EstimateInput{Revenue: []RevenueLine{{Label: "Rooms", Class: ClassContractor, Gross: 150_000_000}}}
	est, _ := ComputeEstimate(in, true, DefaultLateRates())
	var b strings.Builder
	if err := WriteEstimateCSV(&b, r, est); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "DRAFT") {
		t.Fatalf("an unconfirmed estimate export must be stamped DRAFT:\n%s", out)
	}
	if !strings.Contains(out, "s.143(e)") {
		t.Fatalf("the export must carry the rule that produced each tax line:\n%s", out)
	}
	if !strings.Contains(out, "7,500.00") {
		t.Fatalf("the export must carry the computed tax amount:\n%s", out)
	}
}
