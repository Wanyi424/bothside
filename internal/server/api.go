package server

import (
	"encoding/json"
	"net/http"

	"bothside/internal/i18n"
)

// sessionResponse 告诉页面当前的访问情况：是不是远程访问、是否已登录等。
type sessionResponse struct {
	Version       string `json:"version"`
	Remote        bool   `json:"remote"`
	Authenticated bool   `json:"authenticated"`
	PasswordSet   bool   `json:"passwordSet"`
	// SetupDone 表示新手向导已经完成；没完成时页面会引导用户进入向导。
	SetupDone bool `json:"setupDone"`
	// RemoteAccess 只在已登录（或本机访问）时返回。
	RemoteAccess *remoteStatus `json:"remoteAccess,omitempty"`
	// Hostname 是这台 Windows 的计算机名，页面上显示。
	Hostname string `json:"hostname,omitempty"`
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	remote := isRemote(r)
	resp := sessionResponse{
		Version:       s.opts.Version,
		Remote:        remote,
		Authenticated: !remote || s.loggedIn(r),
		PasswordSet:   s.opts.Store.Get().Panel.PasswordHash != "",
		SetupDone:     s.opts.Store.Get().SetupDone(),
	}
	if resp.Authenticated {
		status := s.remoteStatus()
		resp.RemoteAccess = &status
		resp.Hostname = s.opts.Hostname
	}
	writeJSON(w, http.StatusOK, resp)
}

const maxBodyBytes = 64 << 10

// decodeJSON 读取 JSON 请求内容。失败时已经写好错误响应，返回 false。
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, r, http.StatusBadRequest, "请求内容格式不正确", "The request body is not valid JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError 返回错误。message 是给用户看的说明，在不知道页面语言的地方使用（始终是中文）。
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// writeErr 按页面所选的语言返回错误：zh 是中文说明，en 是对应的英文。
func writeErr(w http.ResponseWriter, r *http.Request, status int, zh, en string) {
	writeError(w, status, i18n.T(r.Context(), zh, en))
}

func writeOK(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
