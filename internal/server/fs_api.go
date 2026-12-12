package server

import (
	"context"
	"net/http"

	"bothside/internal/remote"
)

// MacFS 浏览 Mac 上的文件夹（正式运行时就是 *remote.SSH）。
type MacFS interface {
	ListMacFolders(ctx context.Context, host, dir string) (remote.Listing, error)
	MakeMacFolder(ctx context.Context, host, parent, name string) (string, error)
}

// 浏览器拿不到本地文件夹的完整路径，所以由后台读出文件夹列表，在页面上逐级点选（见 docs/design.md 第 17.3 节）。
func (s *Server) routeFS(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/fs/windows", s.handleListWindows)
	mux.HandleFunc("POST /api/fs/windows/mkdir", s.handleMkdirWindows)
	mux.HandleFunc("POST /api/fs/windows/open", s.handleOpenWindows)
	mux.HandleFunc("GET /api/fs/mac", s.handleListMac)
	mux.HandleFunc("POST /api/fs/mac/mkdir", s.handleMkdirMac)
}

type mkdirRequest struct {
	Parent string `json:"parent"`
	Name   string `json:"name"`
}

func (s *Server) handleListWindows(w http.ResponseWriter, r *http.Request) {
	listing, err := remote.ListLocalFolders(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, listing)
}

// handleOpenWindows 在 Windows 的资源管理器里打开一个文件夹，只能在本机操作。
func (s *Server) handleOpenWindows(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if isRemote(r) {
		writeError(w, http.StatusForbidden, "只能在 Windows 本机上打开文件夹")
		return
	}
	if s.opts.System == nil {
		writeError(w, http.StatusServiceUnavailable, "当前系统不支持")
		return
	}
	if exists, _, err := remote.LocalFolderState(req.Path); err != nil || !exists {
		writeError(w, http.StatusBadRequest, "文件夹不存在："+req.Path)
		return
	}
	if err := s.opts.System.OpenFolder(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w)
}

func (s *Server) handleMkdirWindows(w http.ResponseWriter, r *http.Request) {
	var req mkdirRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	created, err := remote.MakeLocalFolder(req.Parent, req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": created})
}

// macHost 返回连接 Mac 用的 SSH 别名；还没完成向导时写好错误响应并返回空字符串。
func (s *Server) macHost(w http.ResponseWriter) string {
	if s.opts.MacFS == nil {
		writeError(w, http.StatusServiceUnavailable, "找不到 ssh 程序。请在 Windows 设置的\"可选功能\"里安装\"OpenSSH 客户端\"。")
		return ""
	}
	alias := s.opts.Store.Get().Mac.SSHAlias
	if alias == "" {
		writeError(w, http.StatusBadRequest, "还没有完成新手向导，bothside 还不知道怎么连接 Mac")
	}
	return alias
}

func (s *Server) handleListMac(w http.ResponseWriter, r *http.Request) {
	host := s.macHost(w)
	if host == "" {
		return
	}
	listing, err := s.opts.MacFS.ListMacFolders(r.Context(), host, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, listing)
}

func (s *Server) handleMkdirMac(w http.ResponseWriter, r *http.Request) {
	host := s.macHost(w)
	if host == "" {
		return
	}
	var req mkdirRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	created, err := s.opts.MacFS.MakeMacFolder(r.Context(), host, req.Parent, req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": created})
}
