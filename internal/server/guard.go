package server

import (
	"context"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"

	"bothside/internal/i18n"
)

type requestInfoKey struct{}

type requestInfo struct {
	remote bool
}

// isRemote 判断请求是否来自 Tailscale 地址上的服务，也就是从 Mac 远程访问。
func isRemote(r *http.Request) bool {
	info, _ := r.Context().Value(requestInfoKey{}).(requestInfo)
	return info.remote
}

// 远程访问时，不登录也能使用的接口。
var publicAPI = map[string]bool{
	"/api/session": true,
	"/api/login":   true,
}

// guard 是所有请求的第一道检查。
func (s *Server) guard(remote bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 不允许其他网站把控制面板嵌进自己的页面，防止诱导用户点击。
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		// 页面用 Cookie 告诉后台自己选的语言，之后的接口都按这个语言给出说明。
		r = r.WithContext(i18n.With(r.Context(), i18n.FromRequest(r)))

		if !s.hostAllowed(remote, r.Host) {
			writeErr(w, r, http.StatusForbidden, "不允许通过这个地址访问控制面板", "The control panel cannot be opened at this address")
			return
		}
		if changesState(r.Method) && !fromPanel(r) {
			writeErr(w, r, http.StatusForbidden, "请求来源不正确", "This request did not come from the control panel")
			return
		}
		if remote && strings.HasPrefix(r.URL.Path, "/api/") && !publicAPI[r.URL.Path] && !s.loggedIn(r) {
			writeErr(w, r, http.StatusUnauthorized, "请先登录", "Please sign in first")
			return
		}
		ctx := context.WithValue(r.Context(), requestInfoKey{}, requestInfo{remote: remote})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// 授权由真正接受请求的监听器决定，不能由请求参数或前端状态指定。
func localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isRemote(r) {
			writeErr(w, r, http.StatusForbidden, "请在运行 bothside 的 Windows 本机上操作", "Use the Windows PC running bothside to make this change.")
			return
		}
		next(w, r)
	}
}
func changesState(method string) bool {
	return method != http.MethodGet && method != http.MethodHead
}

// fromPanel 判断一个会修改内容的请求，是不是控制面板页面自己发出的：
//   - 必须是 JSON 请求。其他网站用普通表单发不出 JSON 请求；用脚本发，浏览器会先询问
//     bothside 是否允许跨站访问，而 bothside 不会允许；
//   - 浏览器带了来源（Origin）时，来源必须就是当前访问的地址。
func fromPanel(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		return false
	}
	return true
}

// hostAllowed 检查请求的目标地址（Host），防止"DNS 重绑定"攻击：
// 恶意网站把自己的域名临时解析到 127.0.0.1，借此操作本机的控制面板。
//   - 本机服务只接受 127.0.0.1 和 localhost；
//   - Tailscale 服务只接受本机的 Tailscale 地址，以及本机的 Tailscale 设备名。
func (s *Server) hostAllowed(remote bool, hostport string) bool {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil || port != strconv.Itoa(s.port) {
		return false
	}
	host = strings.ToLower(host)
	if !remote {
		return host == "127.0.0.1" || host == "localhost"
	}

	s.mu.Lock()
	ip := s.remoteIP
	s.mu.Unlock()
	if ip.IsValid() && host == ip.String() {
		return true
	}
	name := strings.ToLower(s.opts.Hostname)
	if name == "" {
		return false
	}
	return host == name || (strings.HasPrefix(host, name+".") && strings.HasSuffix(host, ".ts.net"))
}
