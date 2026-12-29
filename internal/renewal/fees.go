package renewal

import (
	"fmt"
	"strings"
)

// The fee estimate.
//
// A Philippine local business tax is assessed by the city or municipality on
// the business's gross sales or receipts for the PRECEDING calendar year, under
// its own revenue ordinance. The Local Government Code (RA 7160 s.143) sets
// only the CEILING rate that ordinance may not exceed — and s.191 lets a
// sanggunian raise even that ceiling by up to 10% every five years. So this
// tool cannot know your bill. It estimates it: you give last year's gross and,
// where you can, the rate from your own ordinance or last assessment; where you
// cannot, the tool falls back to the Code ceiling, clearly labelled as a
// maximum, not your rate.
//
// Every estimate is a DRAFT until you confirm that the rates you used came from
// your own ordinance or assessment. That is deliberate: an unconfirmed estimate
// built on ceilings is a worst-case planning figure, never a number to pay or
// file against.

// Classification is a business-tax class under RA 7160 s.143. A tourism
// establishment — hotel, homestay, caterer, restaurant, tour or travel
// operator — is a "contractor" under s.131(h)/s.143(e); the other classes are
// here for an establishment that also, say, retails goods.
type Classification string

const (
	ClassContractor   Classification = "contractor"
	ClassRetailer     Classification = "retailer"
	ClassWholesaler   Classification = "wholesaler"
	ClassManufacturer Classification = "manufacturer"
	ClassOther        Classification = "other"
)

// Classifications lists the classes in interface order.
func Classifications() []Classification {
	return []Classification{ClassContractor, ClassRetailer, ClassWholesaler, ClassManufacturer, ClassOther}
}

// Label is how a class reads in the interface.
func (c Classification) Label() string {
	switch c {
	case ClassContractor:
		return "Contractor / service (hotels, homestays, caterers, tours)"
	case ClassRetailer:
		return "Retailer of goods"
	case ClassWholesaler:
		return "Wholesaler / distributor"
	case ClassManufacturer:
		return "Manufacturer / producer"
	case ClassOther:
		return "Other business (not otherwise taxed)"
	default:
		return string(c)
	}
}

// ParseClassification reads a class, defaulting a blank to contractor, the
// tourism default.
func ParseClassification(raw string) (Classification, error) {
	switch Classification(strings.ToLower(strings.TrimSpace(raw))) {
	case "", ClassContractor:
		return ClassContractor, nil
	case ClassRetailer:
		return ClassRetailer, nil
	case ClassWholesaler:
		return ClassWholesaler, nil
	case ClassManufacturer:
		return ClassManufacturer, nil
	case ClassOther:
		return ClassOther, nil
	default:
		return "", fmt.Errorf("%q is not a business-tax class this tool knows", raw)
	}
}

// DefaultTypeClass suggests the tax class for an establishment type. It only
// pre-fills a dropdown; it changes no arithmetic on its own.
func DefaultTypeClass(t EstablishmentType) Classification { return ClassContractor }

// RevenueLine is one stream of gross sales/receipts and the rate applied to it.
// RatePPM at zero means "use the Code ceiling rule for the class"; any positive
// RatePPM is the owner's own ordinance rate, which wins. Halved marks an
// exporter or a dealer in the essential commodities listed in s.143(c), taxed
// at half the rate that would otherwise apply.
type RevenueLine struct {
	Label   string         `json:"label"`
	Class   Classification `json:"class"`
	Gross   Centavos       `json:"gross"`
	RatePPM int64          `json:"ratePpm"`
	Halved  bool           `json:"halved"`
}

// FeeLine is a flat regulatory fee the owner was assessed or expects — the
// barangay clearance fee, the fire inspection fee, the sanitary permit fee, the
// garbage fee. The tool ships none of these amounts; they are LGU-set and the
// owner types them.
type FeeLine struct {
	Label  string   `json:"label"`
	Amount Centavos `json:"amount"`
}

// EstimateInput persists the owner's fee-estimate entries.
type EstimateInput struct {
	Revenue      []RevenueLine `json:"revenue"`
	Fees         []FeeLine     `json:"fees"`
	CityAddOn    bool          `json:"cityAddOn"`
	BarangayOnly bool          `json:"barangayOnly"`
	Confirmed    bool          `json:"ratesConfirmed"`
	DueOn        Date          `json:"dueOn"`
	PaidOn       Date          `json:"paidOn"`
}

func (e *EstimateInput) normalise() {
	if len(e.Revenue) > MaxRevenueLines {
		e.Revenue = e.Revenue[:MaxRevenueLines]
	}
	if len(e.Fees) > MaxFeeLines {
		e.Fees = e.Fees[:MaxFeeLines]
	}
	for i := range e.Revenue {
		e.Revenue[i].Label = clip(e.Revenue[i].Label)
		if c, err := ParseClassification(string(e.Revenue[i].Class)); err == nil {
			e.Revenue[i].Class = c
		} else {
			e.Revenue[i].Class = ClassContractor
		}
		if e.Revenue[i].RatePPM < 0 || e.Revenue[i].RatePPM > MaxRatePPM {
			e.Revenue[i].RatePPM = 0
		}
		if e.Revenue[i].Gross < 0 {
			e.Revenue[i].Gross = 0
		}
	}
	for i := range e.Fees {
		e.Fees[i].Label = clip(e.Fees[i].Label)
		if e.Fees[i].Amount < 0 {
			e.Fees[i].Amount = 0
		}
	}
	if e.Revenue == nil {
		e.Revenue = []RevenueLine{}
	}
	if e.Fees == nil {
		e.Fees = []FeeLine{}
	}
}

// EstimatedLine is one revenue line's computed tax, with the rule that produced
// it spelled out so the owner can check it.
type EstimatedLine struct {
	Label string         `json:"label"`
	Class Classification `json:"class"`
	Gross Centavos       `json:"gross"`
	Tax   Centavos       `json:"tax"`
	Rule  string         `json:"rule"`
}

// EstimatedFee is one regulatory fee line, echoed back.
type EstimatedFee struct {
	Label  string   `json:"label"`
	Amount Centavos `json:"amount"`
}

// FeeEstimate is the whole worked-out estimate.
type FeeEstimate struct {
	Draft            bool            `json:"draft"`
	Lines            []EstimatedLine `json:"lines"`
	BusinessTax      Centavos        `json:"businessTax"`
	CityAddOn        Centavos        `json:"cityAddOn"`
	BusinessTaxTotal Centavos        `json:"businessTaxTotal"`
	Barangay         bool            `json:"barangay"`
	Fees             []EstimatedFee  `json:"fees"`
	FeesTotal        Centavos        `json:"feesTotal"`
	Subtotal         Centavos        `json:"subtotal"`
	Late             LateCharge      `json:"late"`
	Total            Centavos        `json:"total"`
	Warnings         []string        `json:"warnings"`
	Notes            []string        `json:"notes"`
}

// pctPPM renders a ppm rate as a percentage for a label: 5000 -> "0.5%".
func pctPPM(ppm int64) string {
	whole := ppm / 10_000
	frac := ppm % 10_000
	if frac == 0 {
		return fmt.Sprintf("%d%%", whole)
	}
	s := fmt.Sprintf("%d.%04d", whole, frac)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s + "%"
}

// lineTax computes one revenue line's tax and the rule that produced it.
func lineTax(l RevenueLine) (Centavos, string) {
	if l.Gross <= 0 {
		return 0, "no gross entered"
	}
	var tax Centavos
	var rule string
	if l.RatePPM > 0 {
		tax = applyRate(l.Gross, l.RatePPM)
		rule = fmt.Sprintf("your ordinance rate %s of gross", pctPPM(l.RatePPM))
	} else {
		switch l.Class {
		case ClassRetailer:
			step := Centavos(RetailerStepPesos) * 100
			low, high := l.Gross, Centavos(0)
			if low > step {
				high = low - step
				low = step
			}
			tax = applyRate(low, RetailerLowPPM) + applyRate(high, RetailerHighPPM)
			rule = "Code ceiling, retailer graduated: 2% on gross up to ₱400,000, 1% above (s.143(d))"
		case ClassContractor:
			tax = applyRate(l.Gross, ContractorTopPPM)
			rule = "Code ceiling 0.5% (contractor top bracket, s.143(e)); applies at gross ≥ ₱2M — below that the Code uses a fixed-peso schedule not reproduced here, so enter your assessed rate"
		case ClassWholesaler:
			tax = applyRate(l.Gross, ContractorTopPPM)
			rule = "Code ceiling 0.5% (wholesaler top bracket, s.143(b)); applies at gross ≥ ₱2M — below that enter your assessed rate"
		case ClassManufacturer:
			tax = applyRate(l.Gross, ManufacturerTopPPM)
			rule = "Code ceiling 0.375% (manufacturer top bracket, s.143(a)); below the top bracket enter your assessed rate"
		default: // ClassOther
			tax = applyRate(l.Gross, OtherTopPPM)
			rule = "Code ceiling 2% (business not otherwise taxed, s.143(h))"
		}
	}
	if l.Halved {
		tax = (tax + 1) / 2 // half, rounded up to the centavo (s.143(c))
		rule += "; halved for exporter / essential goods (s.143(c))"
	}
	return tax, rule
}

// ComputeEstimate works out the whole estimate. isCity and isMunicipality come
// from the profile; late rates and the deadline come from settings.
func ComputeEstimate(in EstimateInput, isCity bool, late LateRates) (FeeEstimate, error) {
	out := FeeEstimate{
		Draft:    !in.Confirmed,
		Lines:    []EstimatedLine{},
		Fees:     []EstimatedFee{},
		Warnings: []string{},
		Notes:    []string{},
	}

	var grossTotal Centavos
	for _, l := range in.Revenue {
		tax, rule := lineTax(l)
		out.Lines = append(out.Lines, EstimatedLine{Label: l.Label, Class: l.Class, Gross: l.Gross, Tax: tax, Rule: rule})
		out.BusinessTax += tax
		grossTotal += l.Gross
	}

	if in.BarangayOnly {
		// A very small retailer is taxed on that gross by the barangay only.
		out.Barangay = true
		out.BusinessTax = applyRate(grossTotal, BarangayRetailerPPM)
		out.Lines = []EstimatedLine{{
			Label: "Barangay tax (very small retailer)", Gross: grossTotal, Tax: out.BusinessTax,
			Rule: "RA 7160 s.152(a): a retailer with gross of ₱50,000 or less (city) / ₱30,000 or less (municipality) is taxed on that gross by the barangay only, at up to 1%",
		}}
		limit := BarangayOnlyGrossCity
		if !isCity {
			limit = BarangayOnlyGrossMuni
		}
		if int64(grossTotal) > limit*100 {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Barangay-only applies only to gross of %s or less (your LGU type); your total gross is higher, so the city/municipal business tax likely applies instead.",
				Centavos(limit*100).String()))
		}
	}

	out.BusinessTaxTotal = out.BusinessTax
	if in.CityAddOn && !in.BarangayOnly {
		if !isCity {
			out.Warnings = append(out.Warnings, "The up-to-50% adjustment applies only to a city or a Metro Manila municipality; your LGU is set as an ordinary municipality, so it should not apply.")
		}
		out.CityAddOn = applyRate(out.BusinessTax, CityAdjustmentPPM)
		out.BusinessTaxTotal = out.BusinessTax + out.CityAddOn
		out.Notes = append(out.Notes, "A city or Metro Manila municipality may levy the business tax up to 50% above the Code ceiling (s.144, s.151). This estimate adds that 50%; confirm your own ordinance's figure.")
	}

	for _, f := range in.Fees {
		out.Fees = append(out.Fees, EstimatedFee{Label: f.Label, Amount: f.Amount})
		out.FeesTotal += f.Amount
	}

	out.Subtotal = out.BusinessTaxTotal + out.FeesTotal

	lc, err := LateChargeOn(out.Subtotal, in.DueOn, in.PaidOn, late)
	if err != nil {
		return FeeEstimate{}, err
	}
	out.Late = lc
	out.Total = out.Subtotal + lc.Total

	// The honesty labels, always present so the result never reads as a bill.
	if out.Draft {
		out.Notes = append([]string{"DRAFT — rates not yet confirmed against your ordinance or assessment. This is a worst-case planning figure built partly on the Code's ceiling rates, not your bill."}, out.Notes...)
	} else {
		out.Notes = append([]string{"Estimate based on the rates you confirmed from your own ordinance or assessment. Still an estimate: the LGU's own assessment is the figure you pay."}, out.Notes...)
	}
	if out.BusinessTax == 0 && grossTotal > 0 && !out.Barangay {
		out.Warnings = append(out.Warnings, "The business tax worked out to ₱0.00 even though gross was entered — the rate may be too small for this gross, or rounding dropped it below a centavo. Check the rate.")
	}
	return out, nil
}
