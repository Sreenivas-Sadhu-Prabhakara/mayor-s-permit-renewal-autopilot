package renewal

// Every statutory figure this tool uses lives in this one file, each labelled
// with the law it comes from and whether it is a ceiling the real rate sits at
// or below. Nothing here is your bill. A Philippine local business tax is
// assessed by your own city or municipality under its own revenue ordinance,
// against your own previous-year gross, and the Local Government Code sets only
// the CEILING that ordinance may not exceed — and even the ceiling may have
// been raised by up to 10% every five years under section 191. So every rate
// below is a starting point, shown as unverified in the tool, and the
// arithmetic follows the rate you enter from your own ordinance or assessment
// once you set it.
//
// Sources, verified against law_check on 22 December 2026 and the cited
// statutes:
//   RA 7160 (Local Government Code of 1991), ss. 143, 144, 151, 152, 167, 168, 191
//     https://lawphil.net/statutes/repacts/ra1991/ra_7160_1991.html
//   RA 11032 (Ease of Doing Business Act, 2018)
//     https://lawphil.net/statutes/repacts/ra2018/ra_11032_2018.html
//   RA 11976 (Ease of Paying Taxes Act, 2024)
//     https://lawphil.net/statutes/repacts/ra2024/ra_11976_2024.html
//   RA 9514 (Fire Code of the Philippines, 2008)
//     https://lawphil.net/statutes/repacts/ra2008/ra_9514_2008.html
//   2026 business-permit renewal guide
//     https://www.aureadalaw.com/post/2026-business-permit-renewal-guide-philippines

// ---------- the January renewal window ----------

// Local taxes, fees and charges accrue on 1 January and are payable within the
// first twenty days of January, or of each quarter — RA 7160 s.167. That is
// the usual deadline. A sanggunian may extend it by ordinance, and some cities
// (Quezon City, for one) renew on the permit's own anniversary instead, so the
// day and month are per-LGU settings and the twentieth is only the default.
const (
	DefaultDeadlineMonth = 1  // January
	DefaultDeadlineDay   = 20 // RA 7160 s.167 — the end of the first payment window
)

// ---------- late payment: RA 7160 s.168 (ceilings) ----------
//
// An LGU "may impose a surcharge not exceeding twenty-five percent (25%)" of
// the amount not paid on time, "and an interest ... not exceeding two percent
// (2%) per month of the unpaid amount including the surcharge, until ... paid
// in full: Provided ... the total interest ... shall not exceed thirty-six (36)
// months." These are CEILINGS; your ordinance's rate sits at or below them.
const (
	SurchargeCeilingPPM = 250_000   // 25% of the unpaid amount, charged once
	InterestCeilingPPM  = 20_000    // 2% per month, on the amount including surcharge
	InterestMonthsCap   = 36        // the thirty-six-month limit on interest
	MaxRatePPM          = 1_000_000 // 100%: a sanity ceiling on any editable rate
)

// ---------- local business tax ceilings: RA 7160 s.143 ----------
//
// The tax is on the PRECEDING calendar year's gross sales or receipts
// (s.143, s.146). The rates below are the Code's maxima for the top bracket of
// each class; for gross below the top bracket the Code uses a graduated
// fixed-peso schedule that this tool does NOT reproduce — enter your assessed
// rate instead. Tourism establishments (hotels, homestays, caterers, tour and
// travel agencies, restaurants) are "contractors" under s.131(h)/s.143(e).
const (
	// Retailers — s.143(d). A true two-step percentage schedule at every level:
	// 2% on the part of gross up to PHP 400,000, 1% on the part above. The one
	// class this tool can compute without the fixed-peso schedule.
	RetailerLowPPM    = 20_000 // 2% on gross up to the step
	RetailerHighPPM   = 10_000 // 1% on gross above the step
	RetailerStepPesos = 400_000

	// Contractors and wholesalers/distributors — s.143(e),(b). Top bracket
	// (gross PHP 2,000,000 and up) at not over one-half of one percent.
	ContractorTopPPM   = 5_000 // 0.5%
	ContractorTopGross = 2_000_000

	// Manufacturers — s.143(a). Top bracket at not over 37.5% of 1%.
	ManufacturerTopPPM = 3_750 // 0.375%

	// Businesses not otherwise taxed under s.143 — s.143(h). An LGU may tax
	// them at up to 2% of gross.
	OtherTopPPM = 20_000 // 2%

	// Exporters and dealers in the listed essential commodities — s.143(c): at
	// not more than one-half of the rates that would otherwise apply. Applied
	// as a halving of whichever rate is chosen.
	EssentialHalved = true

	// Cities, and the municipalities within Metro Manila, may levy the taxes
	// at rates up to 50% higher than the ceilings above — s.144, s.151.
	CityAdjustmentPPM = 500_000 // +50% on the computed tax

	// A very small retailer — gross of PHP 50,000 or less in a city, PHP
	// 30,000 or less in a municipality — is taxed on that gross by the
	// barangay only, not the city/municipality, at up to 1% — s.152(a).
	BarangayOnlyGrossCity int64 = 50_000
	BarangayOnlyGrossMuni int64 = 30_000
	BarangayRetailerPPM         = 10_000 // 1%
)

// ---------- taxpayer size: RA 11976 (EOPT Act) ----------
//
// Size is set by the preceding year's gross sales. It drives some BIR
// obligations; this tool records it and shows it, and asserts nothing beyond
// the four bands. The annual PHP 500 BIR registration fee was ABOLISHED by the
// EOPT Act (collection stopped 22 January 2024), so this tool ships no such
// annual fee or task.
const (
	SizeMicroMaxPesos  int64 = 3_000_000     // micro: below PHP 3M
	SizeSmallMaxPesos  int64 = 20_000_000    // small: PHP 3M to below PHP 20M
	SizeMediumMaxPesos int64 = 1_000_000_000 // medium: PHP 20M to below PHP 1B; large at/above
	BooksRetentionYrs        = 5             // keep books and records 5 years — RA 11976
)

// ---------- processing / fire timers: RA 11032 ----------
//
// EODB maximum processing times: 3 working days for simple transactions, 7 for
// complex. On a business-permit renewal, if the fire bureau does not act within
// three working days the application is deemed to carry a provisional fire
// certificate. These are shown as context, not counted into any fee.
const (
	EODBSimpleDays  = 3
	EODBComplexDays = 7
	FireDeemedDays  = 3
)

// ---------- reminder tiers (this tool's own convention) ----------
//
// Escalating reminders before a document's expiry, in days. Sixty days is
// about when a renewal needing an inspection can still be started calmly;
// thirty is the last comfortable moment; seven is an emergency. Not a statutory
// requirement — the owner sets their own.
const (
	DefaultNoticeDays = 60
	DefaultWarnDays   = 30
	DefaultUrgentDays = 7
	MaxTierDays       = 3650
)

// DefaultLeadDays is how long the tool assumes a renewal takes to come through
// once started, used to work back from the deadline to a start-by date. A
// convention, not a published service standard, and editable.
const (
	DefaultLeadDays = 14
	MaxLeadDays     = 365
)

// ---------- sanity caps ----------
const (
	MaxValidityMonths = 720 // sixty years — longer than any permit, short enough to catch a typo
	MaxTextLen        = 500 // cap on any free-text field so a paste cannot bloat the data file
	MaxDocuments      = 500 // a tourism establishment holds a handful of permits, not hundreds
	MaxRevenueLines   = 50  // revenue lines on a fee estimate
	MaxFeeLines       = 100 // regulatory fee line items
)
