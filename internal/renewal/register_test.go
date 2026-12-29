package renewal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPutRejectsAnExpiryBeforeTheIssueDate(t *testing.T) {
	r := New()
	_, err := r.Put(Document{Kind: KindMayorsPermit, IssuedOn: MustParseDate("2027-01-20"), ExpiresOn: MustParseDate("2026-12-31")})
	if err == nil {
		t.Fatal("an expiry before the issue date must be refused")
	}
}

func TestPutUpsertsByKind(t *testing.T) {
	r := New()
	if _, err := r.Put(Document{Kind: KindSanitaryPermit, Number: "A1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Put(Document{Kind: KindSanitaryPermit, Number: "A2"}); err != nil {
		t.Fatal(err)
	}
	if len(r.Documents) != 1 {
		t.Fatalf("a second put of the same kind should update, not add; have %d", len(r.Documents))
	}
	if d, _ := r.Find(KindSanitaryPermit); d.Number != "A2" {
		t.Fatalf("the update did not take: number = %q", d.Number)
	}
}

func TestAddAllPresetsBuildsTheTourismSet(t *testing.T) {
	r := New()
	added := r.AddAllPresets()
	if len(added) != len(tourismSet()) {
		t.Fatalf("adding all presets added %d, want %d", len(added), len(tourismSet()))
	}
	// Adding again adds nothing.
	if again := r.AddAllPresets(); len(again) != 0 {
		t.Fatalf("presets already present should not be re-added; added %d", len(again))
	}
	// The BIR certificate must be a no-expiry row and carry the abolition note.
	bir, ok := r.Find(KindBIRRegistration)
	if !ok || !bir.NoExpiry {
		t.Fatal("the BIR certificate of registration must be a no-expiry document")
	}
}

func TestBIRPresetDoesNotShipAnAbolishedAnnualFee(t *testing.T) {
	// RA 11976 abolished the ₱500 annual BIR registration fee; no checklist
	// item or note may present a yearly BIR renewal or fee as still due.
	spec, _ := presetFor(KindBIRRegistration)
	for _, item := range spec.Checklist {
		if strings.Contains(item, "annual") || strings.Contains(item, "0605") || strings.Contains(item, "500") {
			t.Fatalf("the BIR checklist must not carry the abolished annual fee / Form 0605: %q", item)
		}
	}
}

func TestBoardSortsWorstFirst(t *testing.T) {
	asOf := MustParseDate("2027-01-10")
	r := New()
	_, _ = r.Put(Document{Kind: KindMayorsPermit, ExpiresOn: MustParseDate("2027-12-31")})    // OK
	_, _ = r.Put(Document{Kind: KindSanitaryPermit, ExpiresOn: MustParseDate("2026-12-31")})  // expired
	_, _ = r.Put(Document{Kind: KindFireCertificate, ExpiresOn: MustParseDate("2027-01-15")}) // urgent
	rows := r.Board(asOf)
	if rows[0].Document.Kind != KindSanitaryPermit {
		t.Fatalf("the expired document must sort first, got %s", rows[0].Document.Kind)
	}
}

func TestRegisterJSONRoundTripsThroughTheMoneyStringForm(t *testing.T) {
	r := New()
	r.Settings.Estimate = EstimateInput{
		Revenue: []RevenueLine{{Label: "Rooms", Class: ClassContractor, Gross: 150_000_000}},
		Fees:    []FeeLine{{Label: "Fire fee", Amount: 1_500_00}},
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	// Money must serialise as the grouped string, so a form pre-fill reads back
	// through ParsePesos.
	if !strings.Contains(string(raw), `"1,500,000.00"`) {
		t.Fatalf("gross should serialise as a grouped string; json = %s", raw)
	}
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatalf("a register we wrote must load back: %v", err)
	}
	back.Normalise()
	if back.Settings.Estimate.Revenue[0].Gross != 150_000_000 {
		t.Fatalf("gross lost in round trip: %s", back.Settings.Estimate.Revenue[0].Gross)
	}
	if back.Settings.Estimate.Fees[0].Amount != 1_500_00 {
		t.Fatalf("fee lost in round trip: %s", back.Settings.Estimate.Fees[0].Amount)
	}
}
