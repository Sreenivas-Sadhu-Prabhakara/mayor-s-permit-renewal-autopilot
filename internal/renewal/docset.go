package renewal

import (
	"fmt"
	"strings"
	"unicode"
)

// Kind identifies one document in a renewal set. The preset kinds below are the
// Philippine tourism-establishment set the tool ships with; the owner may add
// any other slug, because no list is ever complete — an LGU can require
// something nobody else does, and a tracker that refuses to hold it is useless.
type Kind string

const (
	KindBarangayClearance Kind = "barangay-clearance"
	KindMayorsPermit      Kind = "mayors-permit"
	KindFireCertificate   Kind = "fire-safety-certificate"
	KindSanitaryPermit    Kind = "sanitary-permit"
	KindBIRRegistration   Kind = "bir-registration"
)

// Basis says where a rule came from, so the tool can mark the difference
// between a sequence a named law fixes and one it merely assumes.
type Basis string

const (
	FromStatute    Basis = "statute"    // a named law puts one document before another
	FromConvention Basis = "convention" // the usual order, but no instrument fixes it
	FromOwner      Basis = "owner"      // the owner set this
)

// Label is how a basis reads in the interface.
func (b Basis) Label() string {
	switch b {
	case FromStatute:
		return "fixed by law"
	case FromConvention:
		return "convention — check locally"
	case FromOwner:
		return "you set this"
	default:
		return string(b)
	}
}

// DocSpec is a preset entry: one document the tool knows how to describe. It is
// a starting point the owner edits, never a table they must accept.
type DocSpec struct {
	Kind Kind `json:"kind"`
	// Title is the document's name as the offices write it.
	Title string `json:"title"`
	// Office is who issues it.
	Office string `json:"office"`
	// Blocks means the mayor's/business permit cannot be renewed until this
	// document is in hand. BlockBasis says whether a named law fixes that.
	Blocks     bool  `json:"blocks"`
	BlockBasis Basis `json:"blockBasis"`
	// NoExpiry marks a document that does not lapse on a date (the BIR
	// certificate of registration), so the tool does not nag for an expiry it
	// should never have.
	NoExpiry bool `json:"noExpiry"`
	// Note is a plain sentence of context, with the governing law where there
	// is one.
	Note string `json:"note"`
	// Checklist is the default list of sub-steps for gathering this document.
	Checklist []string `json:"checklist"`
}

// tourismSet is the Philippine tourism-establishment renewal set. It is the
// starting list; the owner deletes what does not apply and adds what their own
// LGU requires. The ordering reflects what blocks what: the barangay clearance
// and the fire safety inspection certificate are both prerequisites of the
// business permit, fixed by named law.
func tourismSet() []DocSpec {
	return []DocSpec{
		{
			Kind:       KindBarangayClearance,
			Title:      "Barangay business clearance",
			Office:     "Barangay hall where the business is located",
			Blocks:     true,
			BlockBasis: FromStatute,
			Note:       "RA 7160 s.152: no city or municipality issues a business permit until a clearance is first obtained from the barangay. Renewed yearly; fee set by barangay ordinance.",
			Checklist: []string{
				"Previous year's barangay clearance",
				"Barangay clearance application form",
				"Proof of address / lease or tax declaration",
				"Pay the barangay clearance fee (per barangay ordinance)",
			},
		},
		{
			Kind:       KindFireCertificate,
			Title:      "Fire Safety Inspection Certificate (FSIC)",
			Office:     "Bureau of Fire Protection (BFP)",
			Blocks:     true,
			BlockBasis: FromStatute,
			Note:       "RA 9514 (Fire Code): a business permit cannot be issued or renewed without an FSIC. On a renewal, if the BFP does not act within 3 working days the application carries a provisional certificate (RA 11032).",
			Checklist: []string{
				"Fire safety inspection scheduled / done",
				"Fire safety maintenance report where required",
				"Pay the fire safety inspection fee (BFP assessment)",
				"FSIC released",
			},
		},
		{
			Kind:       KindSanitaryPermit,
			Title:      "Sanitary permit",
			Office:     "City / municipal health office",
			Blocks:     true,
			BlockBasis: FromConvention,
			Note:       "PD 856 (Code on Sanitation): a food or accommodation establishment operates on a sanitary permit from the local health officer. Listed among business-permit requirements by every LGU checklist we read, but we found nothing fixing its order against the fire certificate — check your LGU.",
			Checklist: []string{
				"Staff health / medical certificates current",
				"Sanitary inspection scheduled / done",
				"Pay the sanitary permit fee (LGU assessment)",
				"Sanitary permit released",
			},
		},
		{
			Kind:       KindBIRRegistration,
			Title:      "BIR Certificate of Registration (Form 2303)",
			Office:     "BIR Revenue District Office (RDO)",
			Blocks:     false,
			BlockBasis: FromConvention,
			NoExpiry:   true,
			Note:       "The certificate of registration does not expire. The annual PHP 500 registration fee and the January BIR Form 0605 were ABOLISHED by the EOPT Act (RA 11976); there is no yearly BIR renewal or fee. Keep books and records 5 years.",
			Checklist: []string{
				"Certificate of Registration on file",
				"Registered receipts/invoices in use (an invoice is now the sales document, not an official receipt — RA 11976)",
				"Books of accounts kept and current",
			},
		},
		{
			Kind:       KindMayorsPermit,
			Title:      "Mayor's / business permit",
			Office:     "City / municipal Business Permits and Licensing Office (BPLO)",
			Blocks:     false,
			BlockBasis: FromConvention,
			Note:       "The permit being renewed. Payable within the first 20 days of January by default (RA 7160 s.167); some LGUs allow all of January or renew on the permit's anniversary. The local business tax is assessed on last year's gross — estimate it under 'Fee estimate'.",
			Checklist: []string{
				"Barangay clearance in hand",
				"Fire safety inspection certificate in hand",
				"Sanitary permit in hand",
				"Prior-year gross sales declared (sworn statement)",
				"Local business tax and regulatory fees assessed and paid",
				"Mayor's / business permit released",
			},
		},
	}
}

// AllPresets returns the shipped document set.
func AllPresets() []DocSpec { return tourismSet() }

// presetFor returns the spec for a known kind, and whether it is known.
func presetFor(kind Kind) (DocSpec, bool) {
	for _, s := range tourismSet() {
		if s.Kind == kind {
			return s, true
		}
	}
	return DocSpec{}, false
}

// EstablishmentType is the kind of tourism business, which the tool records and
// uses to suggest a default local-business-tax classification. It changes no
// arithmetic on its own; the owner still enters their assessed rate.
type EstablishmentType string

const (
	TypeHomestay     EstablishmentType = "homestay"
	TypeHotel        EstablishmentType = "small-hotel"
	TypeCaterer      EstablishmentType = "caterer"
	TypeTourOperator EstablishmentType = "tour-operator"
	TypeOther        EstablishmentType = "other"
)

// EstablishmentTypes lists the types in interface order.
func EstablishmentTypes() []EstablishmentType {
	return []EstablishmentType{TypeHomestay, TypeHotel, TypeCaterer, TypeTourOperator, TypeOther}
}

// Label is how a type reads in the interface.
func (e EstablishmentType) Label() string {
	switch e {
	case TypeHomestay:
		return "Homestay / guest house"
	case TypeHotel:
		return "Small hotel / inn / pension"
	case TypeCaterer:
		return "Caterer / restaurant"
	case TypeTourOperator:
		return "Tour / travel operator"
	case TypeOther:
		return "Other tourism establishment"
	default:
		return string(e)
	}
}

// ParseEstablishmentType reads a type, defaulting a blank to Other.
func ParseEstablishmentType(raw string) (EstablishmentType, error) {
	switch EstablishmentType(strings.ToLower(strings.TrimSpace(raw))) {
	case TypeHomestay:
		return TypeHomestay, nil
	case TypeHotel:
		return TypeHotel, nil
	case TypeCaterer:
		return TypeCaterer, nil
	case TypeTourOperator:
		return TypeTourOperator, nil
	case "", TypeOther:
		return TypeOther, nil
	default:
		return "", fmt.Errorf("%q is not an establishment type this tool knows", raw)
	}
}

// ParseKind validates a document slug: permissive about which slugs exist,
// strict about their shape, because a slug ends up in a CSV column, a URL query
// and a JSON key.
func ParseKind(raw string) (Kind, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if slug == "" {
		return "", fmt.Errorf("which document? a document needs a short code such as %q", KindMayorsPermit)
	}
	if len(slug) > 60 {
		return "", fmt.Errorf("the document code %q is too long: keep it under 60 characters", raw)
	}
	for _, r := range slug {
		if r == '-' || unicode.IsDigit(r) || (r >= 'a' && r <= 'z') {
			continue
		}
		return "", fmt.Errorf("the document code %q may only use a-z, 0-9 and hyphens", raw)
	}
	return Kind(slug), nil
}

// clip trims a free-text field, drops control characters and caps the length,
// so no single pasted paragraph distorts the data file. It cuts on a rune
// boundary.
func clip(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= MaxTextLen {
		return s
	}
	return string([]rune(s)[:MaxTextLen])
}
