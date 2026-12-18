package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bothside/internal/i18n"
	"bothside/internal/wizard"
)

func (s *Server) routeWizard(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/wizard", s.handleWizardState)
	mux.HandleFunc("POST /api/wizard/check", localOnly(s.handleWizardCheck))
	mux.HandleFunc("POST /api/wizard/{step}/run", localOnly(s.handleWizardRun))
}

func (s *Server) wizardOrError(w http.ResponseWriter, r *http.Request) *wizard.Wizard {
	if s.opts.Wizard == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "设置向导不可用", "The setup wizard is unavailable")
	}
	return s.opts.Wizard
}

func (s *Server) handleWizardState(w http.ResponseWriter, r *http.Request) {
	if wz := s.wizardOrError(w, r); wz != nil {
		writeJSON(w, http.StatusOK, wz.State(i18n.From(r.Context())))
	}
}

// handleWizardCheck 从某一步开始检测（取消正在进行的检测）。
func (s *Server) handleWizardCheck(w http.ResponseWriter, r *http.Request) {
	wz := s.wizardOrError(w, r)
	if wz == nil {
		return
	}
	var req struct {
		From string `json:"from"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.From == "" {
		req.From = wizard.StepPassword
	}
	op, err := wz.StartCheck(req.From, i18n.From(r.Context()))
	if err != nil {
		writeWizardError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"opId": op.ID()})
}

func (s *Server) handleWizardRun(w http.ResponseWriter, r *http.Request) {
	wz := s.wizardOrError(w, r)
	if wz == nil {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "请求内容格式不正确", "The request body is not valid JSON")
		return
	}
	op, err := wz.StartRun(r.PathValue("step"), json.RawMessage(body), !isRemote(r), i18n.From(r.Context()))
	if err != nil {
		writeWizardError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"opId": op.ID()})
}

func writeWizardError(w http.ResponseWriter, err error) {
	var busy *wizard.BusyError
	var input *wizard.InputError
	switch {
	case errors.As(err, &busy):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, wizard.ErrNeedsLocal):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.As(err, &input):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
