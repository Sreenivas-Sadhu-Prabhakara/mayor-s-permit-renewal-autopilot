package renewal

import (
	"strings"
	"testing"
)

func TestEmptyRegisterNeverReadsAsAllClear(t *testing.T) {
	r := New()
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if rd.HasDocuments {
		t.Fatal("an empty register has no documents")
	}
	if rd.AllGatesInHand {
		t.Fatal("an empty register must NOT report every gate in hand — that is the false all-clear this catalog fears")
	}
	if !strings.Contains(strings.ToLower(rd.Message), "nothing recorded") {
		t.Fatalf("the empty-register message must say nothing is recorded, got %q", rd.Message)
	}
}

func TestAMissingBlockingDocumentStandsInTheWay(t *testing.T) {
	r := New()
	r.AddAllPresets()
	// Nothing marked obtained yet: every blocking document should be listed.
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if rd.AllGatesInHand {
		t.Fatal("with nothing obtained, the gates are not in hand")
	}
	blockers := 0
	for _, s := range tourismSet() {
		if s.Blocks {
			blockers++
		}
	}
	if len(rd.Blocking) != blockers {
		t.Fatalf("expected %d blocking documents, got %d", blockers, len(rd.Blocking))
	}
}

func TestObtainedButExpiredBlockingDocumentStillBlocks(t *testing.T) {
	r := New()
	r.AddAllPresets()
	// Mark every document obtained, but give the fire certificate a lapsed date.
	for _, s := range tourismSet() {
		d, _ := r.Find(s.Kind)
		d.Status = StatusObtained
		if !s.NoExpiry {
			d.ExpiresOn = MustParseDate("2027-12-31")
		}
		if s.Kind == KindFireCertificate {
			d.ExpiresOn = MustParseDate("2026-12-31") // lapsed before asOf
		}
		_, _ = r.Put(d)
	}
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if rd.AllGatesInHand {
		t.Fatal("a blocking document whose validity has lapsed must still block")
	}
	found := false
	for _, b := range rd.Blocking {
		if b.Kind == KindFireCertificate {
			found = true
		}
	}
	if !found {
		t.Fatalf("the lapsed fire certificate must be named as a blocker: %+v", rd.Blocking)
	}
}

func TestObtainedBlockingDocWithNoDateCannotBeCalledCurrent(t *testing.T) {
	r := New()
	_, _ = r.Put(Document{Kind: KindBarangayClearance, Blocks: true, Status: StatusObtained}) // no expiry date typed
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if rd.AllGatesInHand {
		t.Fatal("a blocking document marked obtained but with no date recorded cannot be called current")
	}
}

func TestUnrecordedStatutoryGateNeverReadsAsAllInHand(t *testing.T) {
	// The owner records only the barangay clearance, obtained and current, and
	// has not added the FSIC at all. An incomplete register must not report
	// "every gate in hand": the FSIC gates every business permit by named law.
	r := New()
	_, _ = r.Put(Document{
		Kind: KindBarangayClearance, Blocks: true, BlockBasis: FromStatute,
		Status: StatusObtained, ExpiresOn: MustParseDate("2027-12-31"),
	})
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if rd.AllGatesInHand {
		t.Fatal("an unrecorded statutory gate (FSIC) must not read as every gate in hand")
	}
	found := false
	for _, b := range rd.Blocking {
		if b.Kind == KindFireCertificate {
			found = true
			if !strings.Contains(strings.ToLower(b.Reason), "not yet recorded") {
				t.Fatalf("the missing FSIC should say it is not yet recorded, got %q", b.Reason)
			}
		}
	}
	if !found {
		t.Fatalf("the unrecorded FSIC must be named as a blocker: %+v", rd.Blocking)
	}
	// A convention gate the owner has not added (sanitary permit) is a prompt,
	// not a forced blocker — it may not apply to every establishment.
	for _, b := range rd.Blocking {
		if b.Kind == KindSanitaryPermit {
			t.Fatalf("the unrecorded sanitary permit (convention) must not be forced as a blocker: %+v", rd.Blocking)
		}
	}
}

func TestReadySummaryNeverClaimsCompliance(t *testing.T) {
	r := New()
	r.AddAllPresets()
	for _, s := range tourismSet() {
		d, _ := r.Find(s.Kind)
		d.Status = StatusObtained
		if !s.NoExpiry {
			d.ExpiresOn = MustParseDate("2027-12-31")
		}
		_, _ = r.Put(d)
	}
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if !rd.AllGatesInHand {
		t.Fatalf("every gate obtained and current should read as in hand: %q", rd.Message)
	}
	low := strings.ToLower(rd.Message)
	if strings.Contains(low, "compliant") && !strings.Contains(low, "not a finding") {
		t.Fatalf("the message must not claim compliance: %q", rd.Message)
	}
	if !strings.Contains(low, "tracking aid") {
		t.Fatalf("even when all gates are in hand the message must say it is a tracking aid: %q", rd.Message)
	}
}

func TestDeadlineCountdownIsFreshAndRollsOverCorrectly(t *testing.T) {
	r := New() // deadline 20 January
	// Ten days before: 10 days to go.
	rd := r.AssessReadiness(MustParseDate("2027-01-10"))
	if rd.DaysToDeadline != 10 {
		t.Fatalf("Jan 10 to Jan 20 = %d days, want 10", rd.DaysToDeadline)
	}
	if rd.Deadline.String() != "2027-01-20" {
		t.Fatalf("the upcoming deadline from Jan 10 is 2027-01-20, got %s", rd.Deadline)
	}
	// After this year's deadline, it rolls to next January.
	after := r.AssessReadiness(MustParseDate("2027-02-01"))
	if after.Deadline.String() != "2028-01-20" {
		t.Fatalf("after the Jan deadline, the next one is 2028-01-20, got %s", after.Deadline)
	}
	if after.DaysToDeadline < 300 {
		t.Fatalf("the next deadline should be most of a year away, got %d days", after.DaysToDeadline)
	}
}
