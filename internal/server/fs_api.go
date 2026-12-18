package server

import (
	"bothside/internal/config"
	"bothside/internal/i18n"
	"bothside/internal/remote"
	"bothside/internal/shares"
	"context"
	"net/http"
	"strings"
	"time"
)

func (s *Server) routeFS(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/fs/{device}", s.handleList)
	mux.HandleFunc("POST /api/fs/{device}/mkdir", s.handleMkdir)
	mux.HandleFunc("POST /api/fs/windows/open", s.handleOpenWindows)
}

func (s *Server) folderDevice(w http.ResponseWriter, r *http.Request, dir string) (config.Device, bool) {
	id := r.PathValue("device")
	if id == "windows" {
		id = config.LocalID
	}
	d, ok := s.opts.Store.Get().Device(id)
	if !ok {
		if id == config.LegacyMacID && s.opts.Files.SSH == nil {
			writeErr(w, r, 503, "未配置 Mac 连接或 OpenSSH 客户端", "Set up a Mac connection and install the OpenSSH client first.")
		} else {
			writeErr(w, r, 404, "找不到这个连接", "This connection could not be found")
		}
		return d, false
	}
	if dir != "" && (strings.ContainsRune(dir, 0) || d.Method == "local" && !shares.IsWindowsAbs(shares.CleanWindowsPath(dir)) || d.Method != "local" && !strings.HasPrefix(dir, "/")) {
		writeErr(w, r, 400, "请选择设备上的绝对路径", "Enter an absolute path on the device.")
		return d, false
	}
	return d, true
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	d, ok := s.folderDevice(w, r, dir)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if d.Method == "local" {
		dir = shares.CleanWindowsPath(dir)
	}
	listing, err := s.opts.Files.List(ctx, d, dir)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, listing)
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Parent == "" {
		writeErr(w, r, 400, "请选择父目录", "Choose a parent folder")
		return
	}
	d, ok := s.folderDevice(w, r, req.Parent)
	if !ok {
		return
	}
	if d.Method == "local" {
		req.Parent = shares.CleanWindowsPath(req.Parent)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	path, err := s.opts.Files.Mkdir(ctx, d, req.Parent, req.Name)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"path": path})
}
func (s *Server) handleOpenWindows(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if isRemote(r) {
		writeErr(w, r, http.StatusForbidden, "只能在 Windows 本机上打开文件夹", "Open folders from the Windows PC running bothside.")
		return
	}
	if s.opts.System == nil {
		writeErr(w, r, http.StatusServiceUnavailable, "当前系统不支持", "Not supported on this system")
		return
	}
	if !shares.IsWindowsAbs(req.Path) {
		writeErr(w, r, 400, "请选择本机文件夹", "Choose a folder on this computer")
		return
	}
	if exists, _, err := remote.LocalFolderState(req.Path, i18n.From(r.Context())); err != nil || !exists {
		writeError(w, http.StatusBadRequest, i18n.T(r.Context(), "文件夹不存在：", "Folder does not exist: ")+req.Path)
		return
	}
	if err := s.opts.System.OpenFolder(req.Path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeOK(w)
}
