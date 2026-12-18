package server

import (
	"crypto/rand"
	"encoding/hex"
	"maps"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"bothside/internal/config"
	"bothside/internal/i18n"
)

const (
	cookieName = "bothside_session"
	// 远程登录的有效期。登录状态只保存在内存里，bothside 重启后需要重新登录。
	sessionTTL = 30 * 24 * time.Hour

	minPasswordChars = 8
	// bcrypt 只使用密码的前 72 个字节，超出部分会被忽略，所以直接限制长度。
	maxPasswordBytes = 72
)

// sessionStore 保存远程登录的凭证。
type sessionStore struct {
	mu     sync.Mutex
	tokens map[string]time.Time // 凭证 → 过期时间
}

func newSessionStore() *sessionStore {
	return &sessionStore{tokens: map[string]time.Time{}}
}

func (st *sessionStore) create() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	st.mu.Lock()
	now := time.Now()
	// 不再访问的浏览器不会触发 valid，借新登录清掉已过期的凭证。
	maps.DeleteFunc(st.tokens, func(_ string, expires time.Time) bool { return now.After(expires) })
	st.tokens[token] = now.Add(sessionTTL)
	st.mu.Unlock()
	return token
}

func (st *sessionStore) valid(token string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	expires, ok := st.tokens[token]
	if !ok {
		return false
	}
	if time.Now().After(expires) {
		delete(st.tokens, token)
		return false
	}
	return true
}

func (st *sessionStore) remove(token string) {
	st.mu.Lock()
	delete(st.tokens, token)
	st.mu.Unlock()
}

func (st *sessionStore) clear() {
	st.mu.Lock()
	st.tokens = map[string]time.Time{}
	st.mu.Unlock()
}

func (s *Server) loggedIn(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	return err == nil && s.sessions.valid(c.Value)
}

func (s *Server) issueSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    s.sessions.create(),
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

type passwordRequest struct {
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	hash := s.opts.Store.Get().Panel.PasswordHash
	if hash == "" {
		writeErr(w, r, http.StatusBadRequest, "还没有设置访问密码，请先在 Windows 本机上设置", "Set an access password on the Windows PC running bothside first.")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		writeErr(w, r, http.StatusUnauthorized, "密码不正确", "Incorrect password")
		return
	}
	s.issueSession(w)
	writeOK(w)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.sessions.remove(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeOK(w)
}

// handleSetPassword 设置或修改访问密码。
func (s *Server) handleSetPassword(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if utf8.RuneCountInString(req.Password) < minPasswordChars {
		writeErr(w, r, http.StatusBadRequest, "密码至少需要 8 个字符", "Use at least 8 characters.")
		return
	}
	if len(req.Password) > maxPasswordBytes {
		writeErr(w, r, http.StatusBadRequest, "密码太长：最多 72 个英文字符，或 24 个汉字", "The password exceeds the 72-byte limit.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, i18n.T(r.Context(), "生成密码指纹失败：", "Could not hash the password: ")+err.Error())
		return
	}
	if err := s.opts.Store.UpdateWithLang(i18n.From(r.Context()), func(c *config.Config) { c.Panel.PasswordHash = string(hash) }); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 改密码后，之前的远程登录全部失效。如果是在 Mac 上改的，让当前浏览器保持登录。
	s.sessions.clear()
	if isRemote(r) {
		s.issueSession(w)
	}
	// 第一次设置密码后，立即尝试在 Tailscale 地址上开启控制面板。
	s.syncRemote()
	s.opts.Logger.Info("访问密码已更新", "来自远程", isRemote(r))
	writeOK(w)
}
