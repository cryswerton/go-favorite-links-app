package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Handler struct {
	store   *Store
	preview *PreviewFetcher
}

func NewHandler(store *Store, preview *PreviewFetcher) *Handler {
	return &Handler{store: store, preview: preview}
}

func (h *Handler) API(w http.ResponseWriter, r *http.Request) {
	setCommonHeaders(w)
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	ct := r.Header.Get("Content-Type")
	if !strings.Contains(strings.ToLower(ct), "application/json") {
		jsonResponse(w, http.StatusUnsupportedMediaType, map[string]any{
			"ok":    false,
			"error": "Content-Type must be application/json",
		})
		return
	}

	var in map[string]any
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		jsonResponse(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Invalid JSON body",
		})
		return
	}
	action, _ := in["action"].(string)
	if action == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "Invalid JSON body",
		})
		return
	}

	links, err := h.store.ReadLinks()
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not read data"})
		return
	}

	switch action {
	case "list":
		h.handleList(w, in, links)
	case "create":
		h.handleCreate(w, in, links)
	case "update":
		h.handleUpdate(w, in, links)
	case "delete":
		h.handleDelete(w, in, links)
	case "refetch":
		h.handleRefetch(w, in, links)
	case "react":
		h.handleReact(w, in, links)
	default:
		jsonResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown action"})
	}
}

func (h *Handler) DownloadBackup(w http.ResponseWriter, r *http.Request) {
	setCommonHeaders(w)
	if r.Method != http.MethodGet || r.URL.Query().Get("backup") != "1" {
		http.NotFound(w, r)
		return
	}
	body, err := h.store.ReadRawBackup()
	if err != nil {
		http.Error(w, "Could not read backup", http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("links-backup-%s.json", time.Now().UTC().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	_, _ = w.Write(body)
}

func (h *Handler) handleList(w http.ResponseWriter, in map[string]any, links []Link) {
	order := "desc"
	if v, ok := in["order"].(string); ok {
		v = strings.ToLower(v)
		if v == "asc" || v == "desc" {
			order = v
		}
	}
	page := ParsePage(in["page"])
	if page < 1 {
		page = 1
	}
	onlyLoved, _ := in["filter_loved"].(bool)
	onlyLiked, _ := in["filter_liked"].(bool)

	sorted := SortLinksByCreated(links, order)
	filtered := FilterLinksByReactions(sorted, onlyLoved, onlyLiked)
	slice, total, currentPage, perPage := PaginateLinks(filtered, page)

	jsonResponse(w, http.StatusOK, map[string]any{
		"ok":       true,
		"links":    slice,
		"total":    total,
		"page":     currentPage,
		"per_page": perPage,
	})
}

func (h *Handler) handleCreate(w http.ResponseWriter, in map[string]any, links []Link) {
	urlIn, _ := in["url"].(string)
	urlNorm, ok := NormalizeURL(urlIn)
	if !ok {
		jsonResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid URL"})
		return
	}

	if dup := FindIndexByCanonicalURL(links, CanonicalURLKey(urlNorm), ""); dup >= 0 {
		ex := links[dup]
		jsonResponse(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"error": "This link is already saved.",
			"existing": map[string]string{
				"id":  ex.ID,
				"url": ex.URL,
			},
		})
		return
	}

	preview := h.preview.FetchLinkPreview(urlNorm)
	title := strings.TrimSpace(asString(in["title"]))
	if title == "" {
		if preview.Title != "" {
			title = preview.Title
		} else {
			title = urlNorm
		}
	}
	image := strings.TrimSpace(asString(in["image"]))
	if image == "" {
		image = preview.Image
	}

	id, err := randomHex(16)
	if err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not generate ID"})
		return
	}
	newLink := Link{
		ID:        id,
		URL:       urlNorm,
		Title:     title,
		Image:     image,
		Loved:     false,
		Liked:     false,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	links = append(links, newLink)
	if err := h.store.WriteLinks(links); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not save data"})
		return
	}

	var warn any
	if preview.Error != "" {
		warn = preview.Error
	}
	jsonResponse(w, http.StatusCreated, map[string]any{
		"ok":              true,
		"link":            newLink,
		"preview_warning": warn,
	})
}

func (h *Handler) handleUpdate(w http.ResponseWriter, in map[string]any, links []Link) {
	id, _ := in["id"].(string)
	idx := FindByID(links, id)
	if idx < 0 {
		jsonResponse(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Link not found"})
		return
	}

	if _, ok := in["url"]; ok {
		u := asString(in["url"])
		nu, valid := NormalizeURL(u)
		if !valid {
			jsonResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid URL"})
			return
		}
		if dup := FindIndexByCanonicalURL(links, CanonicalURLKey(nu), id); dup >= 0 {
			ex := links[dup]
			jsonResponse(w, http.StatusConflict, map[string]any{
				"ok":    false,
				"error": "This link is already saved.",
				"existing": map[string]string{
					"id":  ex.ID,
					"url": ex.URL,
				},
			})
			return
		}
		links[idx].URL = nu
	}
	if _, ok := in["title"]; ok {
		links[idx].Title = strings.TrimSpace(asString(in["title"]))
	}
	if _, ok := in["image"]; ok {
		links[idx].Image = strings.TrimSpace(asString(in["image"]))
	}

	if err := h.store.WriteLinks(links); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not save data"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"ok": true, "link": links[idx]})
}

func (h *Handler) handleDelete(w http.ResponseWriter, in map[string]any, links []Link) {
	id, _ := in["id"].(string)
	idx := FindByID(links, id)
	if idx < 0 {
		jsonResponse(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Link not found"})
		return
	}
	links = append(links[:idx], links[idx+1:]...)
	if err := h.store.WriteLinks(links); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not save data"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) handleRefetch(w http.ResponseWriter, in map[string]any, links []Link) {
	id, _ := in["id"].(string)
	idx := FindByID(links, id)
	if idx < 0 {
		jsonResponse(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Link not found"})
		return
	}
	if links[idx].URL == "" {
		jsonResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Missing URL"})
		return
	}
	preview := h.preview.FetchLinkPreview(links[idx].URL)
	if preview.Title != "" {
		links[idx].Title = preview.Title
	}
	if preview.Image != "" {
		links[idx].Image = preview.Image
	}
	if err := h.store.WriteLinks(links); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not save data"})
		return
	}
	var warn any
	if preview.Error != "" {
		warn = preview.Error
	}
	jsonResponse(w, http.StatusOK, map[string]any{
		"ok":              true,
		"link":            links[idx],
		"preview_warning": warn,
	})
}

func (h *Handler) handleReact(w http.ResponseWriter, in map[string]any, links []Link) {
	id, _ := in["id"].(string)
	kind := strings.ToLower(asString(in["kind"]))
	if kind != "love" && kind != "like" {
		jsonResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": `kind must be "love" or "like"`})
		return
	}
	idx := FindByID(links, id)
	if idx < 0 {
		jsonResponse(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Link not found"})
		return
	}
	if kind == "love" {
		links[idx].Loved = !links[idx].Loved
	} else {
		links[idx].Liked = !links[idx].Liked
	}
	if err := h.store.WriteLinks(links); err != nil {
		jsonResponse(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "Could not save data"})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"ok": true, "link": links[idx]})
}

func jsonResponse(w http.ResponseWriter, status int, payload map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func setCommonHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
