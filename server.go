package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/mayor-s-permit-renewal-autopilot/internal/renewal"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin and no
// outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/estimate", s.handleEstimate)
	s.mux.HandleFunc("PUT /api/profile", s.handlePutProfile)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("PUT /api/document", s.handlePutDocument)
	s.mux.HandleFunc("DELETE /api/document", s.handleDeleteDocument)
	s.mux.HandleFunc("POST /api/preset", s.handleAddPreset)
	s.mux.HandleFunc("PUT /api/checklist", s.handlePutChecklist)
	s.mux.HandleFunc("GET /api/documents.csv", s.handleExportDocuments)
	s.mux.HandleFunc("GET /api/estimate.csv", s.handleExportEstimate)
}

// ---------- reads ----------

type codeLabel struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type defaultsInfo struct {
	DeadlineMonth    int   `json:"deadlineMonth"`
	DeadlineDay      int   `json:"deadlineDay"`
	SurchargePPM     int64 `json:"surchargePpm"`
	InterestPPM      int64 `json:"interestPpm"`
	InterestCap      int   `json:"interestCapMonths"`
	NoticeDays       int   `json:"noticeDays"`
	WarnDays         int   `json:"warnDays"`
	UrgentDays       int   `json:"urgentDays"`
	RetailerLowPPM   int64 `json:"retailerLowPpm"`
	RetailerHighPPM  int64 `json:"retailerHighPpm"`
	ContractorTopPPM int64 `json:"contractorTopPpm"`
	CityAdjustmentPc int   `json:"cityAdjustmentPercent"`
}

type stateResponse struct {
	Today     renewal.Date        `json:"today"`
	AsOf      renewal.Date        `json:"asOf"`
	DataFile  string              `json:"dataFile"`
	Profile   renewal.Profile     `json:"profile"`
	Settings  renewal.Settings    `json:"settings"`
	Board     []renewal.BoardRow  `json:"board"`
	Counts    renewal.Counts      `json:"counts"`
	Readiness renewal.Readiness   `json:"readiness"`
	Estimate  renewal.FeeEstimate `json:"estimate"`
	Gaps      []renewal.DocSpec   `json:"gaps"`
	Presets   []renewal.DocSpec   `json:"presets"`
	Types     []codeLabel         `json:"types"`
	Classes   []codeLabel         `json:"classes"`
	Defaults  defaultsInfo        `json:"defaults"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{
		Today:    renewal.Today(),
		AsOf:     asOf,
		DataFile: s.store.Path(),
		Presets:  renewal.AllPresets(),
		Board:    []renewal.BoardRow{},
		Gaps:     []renewal.DocSpec{},
		Defaults: defaultsInfo{
			DeadlineMonth:    renewal.DefaultDeadlineMonth,
			DeadlineDay:      renewal.DefaultDeadlineDay,
			SurchargePPM:     renewal.SurchargeCeilingPPM,
			InterestPPM:      renewal.InterestCeilingPPM,
			InterestCap:      renewal.InterestMonthsCap,
			NoticeDays:       renewal.DefaultNoticeDays,
			WarnDays:         renewal.DefaultWarnDays,
			UrgentDays:       renewal.DefaultUrgentDays,
			RetailerLowPPM:   renewal.RetailerLowPPM,
			RetailerHighPPM:  renewal.RetailerHighPPM,
			ContractorTopPPM: renewal.ContractorTopPPM,
			CityAdjustmentPc: 50,
		},
	}
	for _, t := range renewal.EstablishmentTypes() {
		out.Types = append(out.Types, codeLabel{Code: string(t), Label: t.Label()})
	}
	for _, c := range renewal.Classifications() {
		out.Classes = append(out.Classes, codeLabel{Code: string(c), Label: c.Label()})
	}

	s.store.Read(func(reg *renewal.Register) {
		out.Profile = reg.Profile
		out.Settings = reg.Settings
		out.Board = append(out.Board, reg.Board(asOf)...)
		out.Readiness = reg.AssessReadiness(asOf)
		out.Gaps = append(out.Gaps, reg.Gaps()...)
		est, err := renewal.ComputeEstimate(reg.Settings.Estimate, reg.Profile.LGUIsCity, reg.Settings.Late)
		if err == nil {
			out.Estimate = est
		}
	})
	out.Counts = renewal.Summarise(out.Board)
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handleEstimate(w http.ResponseWriter, r *http.Request) {
	var in renewal.EstimateInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var est renewal.FeeEstimate
	if err := s.store.Write(func(reg *renewal.Register) error {
		reg.Settings.Estimate = in
		reg.Normalise()
		var err error
		est, err = renewal.ComputeEstimate(reg.Settings.Estimate, reg.Profile.LGUIsCity, reg.Settings.Late)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, est)
}

func (s *Server) handlePutProfile(w http.ResponseWriter, r *http.Request) {
	var in renewal.Profile
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := renewal.ParseEstablishmentType(string(in.Type)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *renewal.Register) error {
		reg.Profile = in
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type settingsRequest struct {
	DeadlineMonth int               `json:"deadlineMonth"`
	DeadlineDay   int               `json:"deadlineDay"`
	Tiers         renewal.Tiers     `json:"tiers"`
	Late          renewal.LateRates `json:"late"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := in.Tiers.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Late.SurchargePPM < 0 || in.Late.InterestPPM < 0 ||
		in.Late.SurchargePPM > renewal.MaxRatePPM || in.Late.InterestPPM > renewal.MaxRatePPM {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a rate must be between 0%% and 100%%; enter the surcharge and monthly interest your ordinance sets"))
		return
	}
	if err := s.store.Write(func(reg *renewal.Register) error {
		reg.Settings.DeadlineMonth = in.DeadlineMonth
		reg.Settings.DeadlineDay = in.DeadlineDay
		reg.Settings.Tiers = in.Tiers
		reg.Settings.Late = in.Late
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutDocument(w http.ResponseWriter, r *http.Request) {
	var in renewal.Document
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *renewal.Register) error {
		_, err := reg.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	kind, err := renewal.ParseKind(r.URL.Query().Get("kind"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *renewal.Register) error {
		if !reg.Remove(kind) {
			return fmt.Errorf("no %s is on the register", kind)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleAddPreset(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	all := strings.TrimSpace(query.Get("all"))
	if err := s.store.Write(func(reg *renewal.Register) error {
		if all != "" {
			reg.AddAllPresets()
			return nil
		}
		kind, err := renewal.ParseKind(query.Get("kind"))
		if err != nil {
			return err
		}
		_, err = reg.AddPreset(kind)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type checklistRequest struct {
	Kind  renewal.Kind `json:"kind"`
	Index int          `json:"index"`
	Done  bool         `json:"done"`
}

func (s *Server) handlePutChecklist(w http.ResponseWriter, r *http.Request) {
	var in checklistRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *renewal.Register) error {
		return reg.SetChecklistItem(in.Kind, in.Index, in.Done)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleExportDocuments(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="renewal-documents.csv"`)
	s.store.Read(func(reg *renewal.Register) {
		_ = renewal.WriteDocumentsCSV(w, reg, asOf)
	})
}

func (s *Server) handleExportEstimate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="fee-estimate.csv"`)
	s.store.Read(func(reg *renewal.Register) {
		est, err := renewal.ComputeEstimate(reg.Settings.Estimate, reg.Profile.LGUIsCity, reg.Settings.Late)
		if err != nil {
			return
		}
		_ = renewal.WriteEstimateCSV(w, reg, est)
	})
}

// ---------- plumbing ----------

func asOfParam(r *http.Request) (renewal.Date, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if raw == "" {
		return renewal.Today(), nil
	}
	parsed, err := renewal.ParseDate(raw)
	if err != nil {
		return renewal.Date{}, err
	}
	if parsed.Zero() {
		return renewal.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
