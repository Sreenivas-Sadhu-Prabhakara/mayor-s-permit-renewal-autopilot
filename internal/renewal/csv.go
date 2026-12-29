package renewal

import (
	"encoding/csv"
	"fmt"
	"io"
)

// WriteDocumentsCSV writes the document register as a spreadsheet the owner can
// carry to the city hall or keep as a record. It is an export only; the tool
// imports nothing, so a round-trip cannot corrupt the register.
func WriteDocumentsCSV(w io.Writer, r *Register, asOf Date) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()

	_ = cw.Write([]string{"Mayor's-Permit Renewal Autopilot — document register", ""})
	_ = cw.Write([]string{"Establishment", r.Profile.Business})
	_ = cw.Write([]string{"LGU", r.Profile.LGU})
	_ = cw.Write([]string{"As of", asOf.String()})
	_ = cw.Write(nil)
	_ = cw.Write([]string{"document", "office", "gates permit", "basis", "status", "number", "issued", "expires", "days left", "alert", "kept where", "notes"})

	for _, row := range r.Board(asOf) {
		d := row.Document
		gates := "no"
		if d.Blocks {
			gates = "yes"
		}
		daysLeft := ""
		if !d.NoExpiry && !d.ExpiresOn.Zero() {
			daysLeft = fmt.Sprintf("%d", row.Status.DaysLeft)
		}
		_ = cw.Write([]string{
			d.Title, d.Office, gates, Basis(d.BlockBasis).Label(), string(d.Status),
			d.Number, d.IssuedOn.String(), d.ExpiresOn.String(), daysLeft, row.Status.Label, d.Vault, d.Notes,
		})
	}
	return cw.Error()
}

// WriteEstimateCSV writes a worked fee estimate as a spreadsheet, each line
// carrying the rule that produced it so the figures can be checked against the
// LGU's own assessment.
func WriteEstimateCSV(w io.Writer, r *Register, est FeeEstimate) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()

	_ = cw.Write([]string{"Mayor's-Permit Renewal Autopilot — fee estimate", ""})
	_ = cw.Write([]string{"Establishment", r.Profile.Business})
	_ = cw.Write([]string{"LGU", r.Profile.LGU})
	if est.Draft {
		_ = cw.Write([]string{"STATUS", "DRAFT — rates not confirmed against your ordinance; worst-case planning figure, not a bill"})
	} else {
		_ = cw.Write([]string{"STATUS", "Estimate — confirmed against your ordinance/assessment, but still an estimate; the LGU's assessment is what you pay"})
	}
	_ = cw.Write(nil)

	_ = cw.Write([]string{"revenue line", "class", "gross (PHP)", "tax (PHP)", "rule"})
	for _, l := range est.Lines {
		_ = cw.Write([]string{l.Label, string(l.Class), l.Gross.String(), l.Tax.String(), l.Rule})
	}
	_ = cw.Write(nil)

	_ = cw.Write([]string{"", "", "", "business tax", est.BusinessTax.String()})
	if est.CityAddOn > 0 {
		_ = cw.Write([]string{"", "", "", "city add-on (up to +50%)", est.CityAddOn.String()})
	}
	_ = cw.Write([]string{"", "", "", "business tax total", est.BusinessTaxTotal.String()})
	_ = cw.Write(nil)

	_ = cw.Write([]string{"regulatory fee", "amount (PHP)"})
	for _, f := range est.Fees {
		_ = cw.Write([]string{f.Label, f.Amount.String()})
	}
	_ = cw.Write([]string{"regulatory fees total", est.FeesTotal.String()})
	_ = cw.Write(nil)

	_ = cw.Write([]string{"subtotal", est.Subtotal.String()})
	if est.Late.Applies {
		_ = cw.Write([]string{"surcharge (late)", est.Late.Surcharge.String()})
		_ = cw.Write([]string{"interest (late)", est.Late.Interest.String()})
	}
	_ = cw.Write([]string{"ESTIMATED TOTAL", est.Total.String()})
	return cw.Error()
}
