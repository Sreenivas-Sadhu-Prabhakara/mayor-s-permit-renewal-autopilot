package renewal

import "fmt"

// What a late renewal payment adds.
//
// The rates are RA 7160 s.168: an LGU may impose a surcharge not exceeding 25%
// of the amount not paid on time, and interest not exceeding 2% per month of
// the unpaid amount INCLUDING the surcharge, until paid, the total interest
// capped at 36 months. Those are CEILINGS; your own revenue ordinance sets the
// rate that applies to you, at or below them. Interest runs per month or
// fraction of a month, so one day late already costs a whole month's interest —
// which is why the first day late is the expensive one.
//
// The result is labelled the worst case, not a bill.
type LateCharge struct {
	Applies    bool     `json:"applies"`
	Base       Centavos `json:"base"`
	DaysLate   int      `json:"daysLate"`
	MonthsLate int      `json:"monthsLate"`
	// InterestMonths is MonthsLate capped at the 36-month limit.
	InterestMonths int      `json:"interestMonths"`
	Capped         bool     `json:"capped"`
	SurchargePPM   int64    `json:"surchargePpm"`
	InterestPPM    int64    `json:"interestPpm"`
	Surcharge      Centavos `json:"surcharge"`
	Interest       Centavos `json:"interest"`
	Total          Centavos `json:"total"`
	Basis          string   `json:"basis"`
	Note           string   `json:"note"`
}

// LateChargeOn prices a payment made on paidOn for an amount due on dueOn. A
// payment on or before the due date adds nothing. A zero due or paid date means
// the owner has not said when, so there is simply no late charge to show — it
// is not an error, because the fee estimate stands on its own without dates.
func LateChargeOn(base Centavos, dueOn, paidOn Date, rates LateRates) (LateCharge, error) {
	out := LateCharge{
		Base:         base,
		SurchargePPM: rates.SurchargePPM,
		InterestPPM:  rates.InterestPPM,
		Basis: "Surcharge and interest under RA 7160 s.168, which sets them as ceilings an LGU may not exceed. " +
			"Your own city or municipal revenue ordinance sets the rate that applies to you, at or below them.",
	}
	if base < 0 {
		return LateCharge{}, fmt.Errorf("a negative amount is not an amount")
	}
	if rates.SurchargePPM < 0 || rates.InterestPPM < 0 {
		return LateCharge{}, fmt.Errorf("a negative rate is not a rate")
	}
	if rates.SurchargePPM > MaxRatePPM || rates.InterestPPM > MaxRatePPM {
		return LateCharge{}, fmt.Errorf("a rate above 100%% is not a rate; enter the surcharge and monthly interest your ordinance sets")
	}
	if dueOn.Zero() || paidOn.Zero() {
		out.Note = "Enter both the due date and the date paid (or planned) to see what being late would add."
		out.Total = 0
		return out, nil
	}

	out.DaysLate = DaysBetween(dueOn, paidOn)
	out.MonthsLate = MonthsBetween(dueOn, paidOn)
	if out.DaysLate < 0 {
		out.DaysLate = 0
	}
	if out.MonthsLate == 0 {
		out.Note = "Paid on or before the deadline, so nothing is added."
		out.Total = 0
		return out, nil
	}

	out.Applies = true
	cap := rates.InterestCap
	if cap <= 0 {
		cap = InterestMonthsCap
	}
	out.InterestMonths = out.MonthsLate
	if out.InterestMonths > cap {
		out.InterestMonths = cap
		out.Capped = true
	}

	out.Surcharge = applyRate(base, rates.SurchargePPM)
	// Interest runs on the unpaid amount including the surcharge, per s.168.
	out.Interest = applyRate(base+out.Surcharge, rates.InterestPPM*int64(out.InterestMonths))
	out.Total = out.Surcharge + out.Interest

	out.Note = fmt.Sprintf("%s late, charged as %s of interest (a part month counts as a whole one).",
		plural(out.DaysLate, "day", "days"), plural(out.InterestMonths, "month", "months"))
	if out.Capped {
		out.Note += fmt.Sprintf(" The interest is capped at %d months.", cap)
	}
	return out, nil
}
