package renewal

import (
	"fmt"
	"time"
)

// Readiness answers the question the owner actually has in the second week of
// January: how much of the renewal is done, and is anything that gates the
// business permit still missing? It never gives a bare yes/no, never says the
// owner is "compliant" or "permitted" — the tool knows only what was typed in —
// and an empty register reads as "nothing recorded yet", never as "all clear".
type Readiness struct {
	AsOf           Date           `json:"asOf"`
	Deadline       Date           `json:"deadline"`
	DaysToDeadline int            `json:"daysToDeadline"`
	DeadlineNote   string         `json:"deadlineNote"`
	HasDocuments   bool           `json:"hasDocuments"`
	Total          int            `json:"total"`
	Obtained       int            `json:"obtained"`
	Blocking       []BlockingItem `json:"blocking"` // documents that gate the permit and are not yet in hand and current
	Lapsed         []BlockingItem `json:"lapsed"`   // documents whose recorded validity has expired
	Gaps           []string       `json:"gaps"`     // shipped documents not yet added — a prompt, not a finding
	AllGatesInHand bool           `json:"allGatesInHand"`
	Message        string         `json:"message"`
}

// BlockingItem names one document standing in the way, with why.
type BlockingItem struct {
	Kind   Kind   `json:"kind"`
	Title  string `json:"title"`
	Office string `json:"office"`
	Reason string `json:"reason"`
	Basis  string `json:"basis"`
}

// nextDeadline is the upcoming occurrence of the LGU's renewal date on or after
// asOf. Taking the day fresh at asOf (which the server sets to today at request
// time) is what stops a page left open overnight showing yesterday's count.
func (r *Register) nextDeadline(asOf Date) Date {
	m := time.Month(r.Settings.DeadlineMonth)
	d := r.Settings.DeadlineDay
	// Clamp the day into the month so 31 in a 30-day month does not roll over.
	if last := DaysInMonth(asOf.Year, m); d > last {
		d = last
	}
	candidate := NewDate(asOf.Year, m, d)
	if candidate.Before(asOf) {
		y := asOf.Year + 1
		dd := r.Settings.DeadlineDay
		if last := DaysInMonth(y, m); dd > last {
			dd = last
		}
		candidate = NewDate(y, m, dd)
	}
	return candidate
}

// AssessReadiness builds the readiness summary as of a day.
func (r *Register) AssessReadiness(asOf Date) Readiness {
	out := Readiness{
		AsOf:     asOf,
		Blocking: []BlockingItem{},
		Lapsed:   []BlockingItem{},
		Gaps:     []string{},
	}
	out.Deadline = r.nextDeadline(asOf)
	out.DaysToDeadline = DaysBetween(asOf, out.Deadline)
	out.DeadlineNote = fmt.Sprintf("%d %s is this tool's default (RA 7160 s.167, first 20 days of January). A sanggunian may extend it, and some cities renew on the permit's anniversary — set your own LGU's date under Settings.",
		r.Settings.DeadlineDay, time.Month(r.Settings.DeadlineMonth).String())

	for _, spec := range r.Gaps() {
		out.Gaps = append(out.Gaps, spec.Title)
	}

	out.Total = len(r.Documents)
	out.HasDocuments = out.Total > 0
	if !out.HasDocuments {
		out.Message = "Nothing recorded yet. Add the renewal set under Documents and type in your own dates and reference numbers. This is not a finding that you are ready — it is an empty register."
		return out
	}

	for _, d := range r.Documents {
		if d.Status == StatusObtained {
			out.Obtained++
		}
		status := StatusOf(d.ExpiresOn, asOf, d.NoExpiry, r.Settings.Tiers)

		// A document that gates the business permit: is it in hand AND current?
		if d.Blocks {
			switch {
			case d.Status != StatusObtained:
				out.Blocking = append(out.Blocking, BlockingItem{
					Kind: d.Kind, Title: d.Title, Office: d.Office, Basis: string(d.BlockBasis),
					Reason: "not yet marked obtained",
				})
			case status.Expired():
				out.Blocking = append(out.Blocking, BlockingItem{
					Kind: d.Kind, Title: d.Title, Office: d.Office, Basis: string(d.BlockBasis),
					Reason: fmt.Sprintf("marked obtained, but the recorded validity %s", status.Label),
				})
			case status.Level == LevelUnknown:
				out.Blocking = append(out.Blocking, BlockingItem{
					Kind: d.Kind, Title: d.Title, Office: d.Office, Basis: string(d.BlockBasis),
					Reason: "marked obtained, but no expiry date was recorded, so it cannot be called current",
				})
			}
		}
		// Any document — blocking or not — whose recorded validity has lapsed.
		if status.Expired() {
			out.Lapsed = append(out.Lapsed, BlockingItem{
				Kind: d.Kind, Title: d.Title, Office: d.Office,
				Reason: status.Label,
			})
		}
	}

	// A shipped gate document the owner has not recorded at all still stands in
	// the way: an incomplete register (some documents added, a gate missing)
	// must not read as "every gate in hand" — the false all-clear this catalog
	// fears most. Only the gates a named law makes universal for every business
	// permit (barangay clearance, FSIC) are forced here; a convention gate (the
	// sanitary permit) may genuinely not apply to a given establishment, so it
	// stays a prompt in Gaps rather than a blocker.
	for _, spec := range tourismSet() {
		if !spec.Blocks || spec.BlockBasis != FromStatute {
			continue
		}
		if _, exists := r.Find(spec.Kind); exists {
			continue
		}
		out.Blocking = append(out.Blocking, BlockingItem{
			Kind: spec.Kind, Title: spec.Title, Office: spec.Office, Basis: string(spec.BlockBasis),
			Reason: "not yet recorded on this register",
		})
	}

	out.AllGatesInHand = len(out.Blocking) == 0
	switch {
	case !out.AllGatesInHand:
		out.Message = fmt.Sprintf("%s still stand between you and the business permit as of %s. See the list below.",
			plural(len(out.Blocking), "document", "documents"), asOf)
	case len(out.Lapsed) > 0:
		out.Message = fmt.Sprintf("Every document that gates the business permit is in hand and current as of %s, but %s has a lapsed validity — review the list. (A tracking aid, not a compliance finding.)",
			asOf, plural(len(out.Lapsed), "other document", "other documents"))
	default:
		out.Message = fmt.Sprintf("Every document that gates the business permit is marked obtained and current as of %s. This is a tracking aid based only on what you entered — not a finding that you are compliant or permitted. Confirm requirements with your LGU.", asOf)
	}
	return out
}
