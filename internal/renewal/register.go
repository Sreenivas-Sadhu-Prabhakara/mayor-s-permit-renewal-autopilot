package renewal

import (
	"fmt"
	"sort"
	"strings"
)

// DataVersion tags the on-disk shape of the register, so a later build that
// adds a field can tell an old file from a new one and migrate it rather than
// misread it.
const DataVersion = "mprat-v1"

// Register is the whole of one establishment's renewal file: who they are, the
// documents they hold, and their settings. It is the owner's own working
// record, not a legally significant register — a document is edited in place as
// its number or dates become known, and a fee estimate is a calculation, not an
// immutable event — so there is no hash chain and no append-only log here, and
// the tool does not claim to be tamper-evident.
type Register struct {
	Version   string     `json:"version"`
	Profile   Profile    `json:"profile"`
	Settings  Settings   `json:"settings"`
	Documents []Document `json:"documents"`
}

// Profile is the establishment. LGUIsCity matters to the tax: a city or a Metro
// Manila municipality may levy the local business tax up to 50% above the Code
// ceilings, and the very-small-retailer barangay-only threshold differs between
// a city and a municipality.
type Profile struct {
	Business  string            `json:"business"`
	LGU       string            `json:"lgu"`
	LGUIsCity bool              `json:"lguIsCity"`
	Type      EstablishmentType `json:"type"`
	PriorYear int               `json:"priorYear"` // the calendar year the gross-sales figures are for
}

// Settings are the per-LGU and per-owner knobs. The deadline defaults to 20
// January but is editable because a sanggunian may extend it and some cities
// use the permit's anniversary; the tax and late rates default to the Code
// ceilings and are editable because the real rate is the LGU's own.
type Settings struct {
	DeadlineMonth int           `json:"deadlineMonth"`
	DeadlineDay   int           `json:"deadlineDay"`
	Tiers         Tiers         `json:"tiers"`
	Late          LateRates     `json:"late"`
	Estimate      EstimateInput `json:"estimate"`
}

// LateRates hold the surcharge and interest an LGU charges on a late payment,
// as parts per million and a month cap. They default to the RA 7160 s.168
// ceilings and are the worst case until the owner enters their own ordinance's.
type LateRates struct {
	SurchargePPM int64 `json:"surchargePpm"`
	InterestPPM  int64 `json:"interestPpm"`
	InterestCap  int   `json:"interestCapMonths"`
}

// DefaultLateRates are the section 168 ceilings.
func DefaultLateRates() LateRates {
	return LateRates{SurchargePPM: SurchargeCeilingPPM, InterestPPM: InterestCeilingPPM, InterestCap: InterestMonthsCap}
}

// DocStatus is how far along gathering one document is. It is the owner's own
// assertion, separate from whether the document's expiry date has lapsed.
type DocStatus string

const (
	StatusNotStarted DocStatus = "not-started"
	StatusInProgress DocStatus = "in-progress"
	StatusObtained   DocStatus = "obtained"
)

// ParseDocStatus reads a status, defaulting a blank to not-started.
func ParseDocStatus(raw string) (DocStatus, error) {
	switch DocStatus(strings.ToLower(strings.TrimSpace(raw))) {
	case "", StatusNotStarted:
		return StatusNotStarted, nil
	case StatusInProgress:
		return StatusInProgress, nil
	case StatusObtained:
		return StatusObtained, nil
	default:
		return "", fmt.Errorf("%q is not a status: use not-started, in-progress or obtained", raw)
	}
}

// ChecklistItem is one sub-step of gathering a document.
type ChecklistItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Document is one permit, clearance or certificate in the renewal set. Vault is
// the "document vault": a reference in the owner's own words to WHERE the paper
// or file is kept — a drawer, a folder path, a cloud link. The tool never reads,
// copies, uploads or stores the document itself; it stores only this pointer,
// so there is nothing here to leak or lose.
type Document struct {
	Kind       Kind            `json:"kind"`
	Title      string          `json:"title"`
	Office     string          `json:"office"`
	Blocks     bool            `json:"blocks"`
	BlockBasis Basis           `json:"blockBasis"`
	NoExpiry   bool            `json:"noExpiry"`
	Note       string          `json:"note"`
	Number     string          `json:"number"`
	IssuedOn   Date            `json:"issuedOn"`
	ExpiresOn  Date            `json:"expiresOn"`
	Vault      string          `json:"vault"`
	Status     DocStatus       `json:"status"`
	Checklist  []ChecklistItem `json:"checklist"`
	Notes      string          `json:"notes"`
}

// New starts an empty register with the shipped defaults. It holds no documents
// — the owner adds the ones that apply — so an empty file reads as "nothing
// recorded yet", never as "all clear".
func New() *Register {
	return &Register{
		Version: DataVersion,
		Profile: Profile{Type: TypeOther},
		Settings: Settings{
			DeadlineMonth: DefaultDeadlineMonth,
			DeadlineDay:   DefaultDeadlineDay,
			Tiers:         DefaultTiers(),
			Late:          DefaultLateRates(),
			Estimate:      EstimateInput{},
		},
		Documents: []Document{},
	}
}

// Normalise fixes up a freshly loaded or freshly edited register so the rest of
// the code can trust it: it clamps settings into range, sorts documents, and
// recomputes the derived display strings on the estimate.
func (r *Register) Normalise() {
	if r.Version == "" {
		r.Version = DataVersion
	}
	r.Profile.Business = clip(r.Profile.Business)
	r.Profile.LGU = clip(r.Profile.LGU)
	if t, err := ParseEstablishmentType(string(r.Profile.Type)); err == nil {
		r.Profile.Type = t
	} else {
		r.Profile.Type = TypeOther
	}

	if r.Settings.DeadlineMonth < 1 || r.Settings.DeadlineMonth > 12 {
		r.Settings.DeadlineMonth = DefaultDeadlineMonth
	}
	if r.Settings.DeadlineDay < 1 || r.Settings.DeadlineDay > 31 {
		r.Settings.DeadlineDay = DefaultDeadlineDay
	}
	r.Settings.Tiers = r.Settings.Tiers.Normalise()
	r.Settings.Late = r.Settings.Late.normalise()
	r.Settings.Estimate.normalise()

	for i := range r.Documents {
		r.Documents[i].normalise()
	}
	sort.SliceStable(r.Documents, func(i, j int) bool {
		return presetOrder(r.Documents[i].Kind) < presetOrder(r.Documents[j].Kind)
	})
}

func (lr LateRates) normalise() LateRates {
	if lr.SurchargePPM < 0 || lr.SurchargePPM > MaxRatePPM {
		lr.SurchargePPM = SurchargeCeilingPPM
	}
	if lr.InterestPPM < 0 || lr.InterestPPM > MaxRatePPM {
		lr.InterestPPM = InterestCeilingPPM
	}
	if lr.InterestCap <= 0 || lr.InterestCap > 1200 {
		lr.InterestCap = InterestMonthsCap
	}
	return lr
}

func (d *Document) normalise() {
	d.Title = clip(d.Title)
	d.Office = clip(d.Office)
	d.Note = clip(d.Note)
	d.Number = clip(d.Number)
	d.Vault = clip(d.Vault)
	d.Notes = clip(d.Notes)
	if s, err := ParseDocStatus(string(d.Status)); err == nil {
		d.Status = s
	} else {
		d.Status = StatusNotStarted
	}
	if b, err := ParseBasis(string(d.BlockBasis)); err == nil {
		d.BlockBasis = b
	} else {
		d.BlockBasis = FromOwner
	}
	if d.NoExpiry {
		d.ExpiresOn = Date{}
	}
	if d.Checklist == nil {
		d.Checklist = []ChecklistItem{}
	}
	for i := range d.Checklist {
		d.Checklist[i].Text = clip(d.Checklist[i].Text)
	}
}

// ParseBasis reads a basis, defaulting a blank to the owner's own.
func ParseBasis(raw string) (Basis, error) {
	switch Basis(strings.ToLower(strings.TrimSpace(raw))) {
	case FromStatute:
		return FromStatute, nil
	case FromConvention:
		return FromConvention, nil
	case "", FromOwner:
		return FromOwner, nil
	default:
		return "", fmt.Errorf("%q is not a basis: use statute, convention or owner", raw)
	}
}

// presetOrder keeps the shipped documents in their chain order and puts any
// owner-added kind after them, stably.
func presetOrder(kind Kind) int {
	for i, s := range tourismSet() {
		if s.Kind == kind {
			return i
		}
	}
	return len(tourismSet()) + 1
}

// Find returns the document of a kind, and whether it is present.
func (r *Register) Find(kind Kind) (Document, bool) {
	for _, d := range r.Documents {
		if d.Kind == kind {
			return d, true
		}
	}
	return Document{}, false
}

// Put adds a document or updates the one of the same kind in place. A document
// here is the owner's own record and is meant to be corrected as numbers and
// dates arrive, so updating it is the ordinary case, not a rewrite of history.
func (r *Register) Put(in Document) (Document, error) {
	kind, err := ParseKind(string(in.Kind))
	if err != nil {
		return Document{}, err
	}
	in.Kind = kind
	if strings.TrimSpace(in.Title) == "" {
		if spec, ok := presetFor(kind); ok {
			in.Title = spec.Title
		} else {
			in.Title = string(kind)
		}
	}
	if !in.IssuedOn.Zero() && !in.ExpiresOn.Zero() && in.ExpiresOn.Before(in.IssuedOn) {
		return Document{}, fmt.Errorf("the expiry date %s is before the issue date %s", in.ExpiresOn, in.IssuedOn)
	}
	in.normalise()

	for i := range r.Documents {
		if r.Documents[i].Kind == kind {
			r.Documents[i] = in
			return in, nil
		}
	}
	if len(r.Documents) >= MaxDocuments {
		return Document{}, fmt.Errorf("this register already holds %d documents, which is as many as the tool keeps", MaxDocuments)
	}
	r.Documents = append(r.Documents, in)
	r.Normalise()
	return in, nil
}

// Remove deletes the document of a kind, reporting whether there was one.
func (r *Register) Remove(kind Kind) bool {
	for i := range r.Documents {
		if r.Documents[i].Kind == kind {
			r.Documents = append(r.Documents[:i], r.Documents[i+1:]...)
			return true
		}
	}
	return false
}

// AddPreset adds a shipped document by kind, pre-filled from its spec, if it is
// not already on the register.
func (r *Register) AddPreset(kind Kind) (Document, error) {
	spec, ok := presetFor(kind)
	if !ok {
		return Document{}, fmt.Errorf("%q is not one of the tool's starting documents; add it by hand", kind)
	}
	if _, exists := r.Find(kind); exists {
		return Document{}, fmt.Errorf("%s is already on the register", spec.Title)
	}
	return r.Put(fromSpec(spec))
}

// AddAllPresets adds every shipped document not already present, returning the
// ones it added.
func (r *Register) AddAllPresets() []Document {
	var added []Document
	for _, spec := range tourismSet() {
		if _, exists := r.Find(spec.Kind); exists {
			continue
		}
		if d, err := r.Put(fromSpec(spec)); err == nil {
			added = append(added, d)
		}
	}
	return added
}

func fromSpec(spec DocSpec) Document {
	items := make([]ChecklistItem, 0, len(spec.Checklist))
	for _, t := range spec.Checklist {
		items = append(items, ChecklistItem{Text: t})
	}
	return Document{
		Kind:       spec.Kind,
		Title:      spec.Title,
		Office:     spec.Office,
		Blocks:     spec.Blocks,
		BlockBasis: spec.BlockBasis,
		NoExpiry:   spec.NoExpiry,
		Note:       spec.Note,
		Status:     StatusNotStarted,
		Checklist:  items,
	}
}

// SetChecklistItem ticks or unticks one checklist row of one document.
func (r *Register) SetChecklistItem(kind Kind, index int, done bool) error {
	for i := range r.Documents {
		if r.Documents[i].Kind != kind {
			continue
		}
		if index < 0 || index >= len(r.Documents[i].Checklist) {
			return fmt.Errorf("that document has no checklist item number %d", index)
		}
		r.Documents[i].Checklist[index].Done = done
		return nil
	}
	return fmt.Errorf("no %s is on the register", kind)
}

// Gaps lists the shipped documents the owner has not added yet, as a prompt to
// decide whether each applies — never a finding that the owner is breaking the
// law, because whether an establishment needs a given permit depends on what it
// does and where.
func (r *Register) Gaps() []DocSpec {
	var gaps []DocSpec
	for _, spec := range tourismSet() {
		if _, exists := r.Find(spec.Kind); !exists {
			gaps = append(gaps, spec)
		}
	}
	return gaps
}

// BoardRow is one document with its traffic-light status as of a day.
type BoardRow struct {
	Document Document `json:"document"`
	Status   Status   `json:"status"`
}

// Board returns every document with its status, worst first.
func (r *Register) Board(asOf Date) []BoardRow {
	rows := make([]BoardRow, 0, len(r.Documents))
	for _, d := range r.Documents {
		rows = append(rows, BoardRow{
			Document: d,
			Status:   StatusOf(d.ExpiresOn, asOf, d.NoExpiry, r.Settings.Tiers),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Status.rank() != rows[j].Status.rank() {
			return rows[i].Status.rank() < rows[j].Status.rank()
		}
		return presetOrder(rows[i].Document.Kind) < presetOrder(rows[j].Document.Kind)
	})
	return rows
}
