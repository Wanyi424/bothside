package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bothside/internal/wizard"
)

func (s *Server) routeWizard(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/wizard", s.handleWizardState)
	mux.HandleFunc("POST /api/wizard/check", localOnly(s.handleWizardCheck))
	mux.HandleFunc("POST /api/wizard/{step}/run", localOnly(s.handleWizardRun))
}

func (s *Server) wizardOrError(w http.ResponseWriter) *wizard.Wizard {
	if s.opts.Wizard == nil {
		writeError(w, http.StatusServiceUnavailable, "设置向导不可用")
	}
	return s.opts.Wizard
}

func (s *Server) handleWizardState(w http.ResponseWriter, r *http.Request) {
	if wz := s.wizardOrError(w); wz != nil {
		writeJSON(w, http.StatusOK, wz.State())
	}
}

// handleWizardCheck 从某一步开始检测（取消正在进行的检测）。
func (s *Server) handleWizardCheck(w http.ResponseWriter, r *http.Request) {
	wz := s.wizardOrError(w)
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
	op, err := wz.StartCheck(req.From)
	if err != nil {
		writeWizardError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"opId": op.ID()})
}

func (s *Server) handleWizardRun(w http.ResponseWriter, r *http.Request) {
	wz := s.wizardOrError(w)
	if wz == nil {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "请求内容格式不正确")
		return
	}
	op, err := wz.StartRun(r.PathValue("step"), json.RawMessage(body), !isRemote(r))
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
