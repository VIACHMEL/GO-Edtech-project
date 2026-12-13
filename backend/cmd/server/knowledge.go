package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/boardhttp"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func registerKnowledge(mux *http.ServeMux, store *db.DB, sessions *sessions) {
	for _, resource := range []string{"videos", "materials"} {
		prefix := "/api/v1/teacher/knowledge/" + resource
		for _, pattern := range []string{"GET " + prefix, "POST " + prefix, "GET " + prefix + "/{id}", "PUT " + prefix + "/{id}"} {
			mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
				knowledgeMaterials(w, r, store, sessions, "teacher", resource == "videos")
			})
		}
		mux.HandleFunc("GET /api/v1/student/knowledge/"+resource, func(w http.ResponseWriter, r *http.Request) {
			knowledgeMaterials(w, r, store, sessions, "student", resource == "videos")
		})
	}
	conversions := make(chan struct{}, 2)
	mux.HandleFunc("POST /api/v1/teacher/knowledge/materials/upload", func(w http.ResponseWriter, r *http.Request) {
		uploadKnowledgeDocument(w, r, store, sessions, conversions)
	})
	actor := boardActor(store, sessions)
	for _, role := range []string{"teacher", "student"} {
		for _, asset := range []string{"preview", "download"} {
			mux.HandleFunc("GET /api/v1/"+role+"/knowledge/materials/{id}/"+asset, func(w http.ResponseWriter, r *http.Request) {
				knowledgeDocument(w, r, store, actor, role == "teacher", asset == "preview")
			})
		}
	}
}

func knowledgeMaterials(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions, role string, onlyVideos bool) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != role {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Раздел недоступен для этой роли"})
		return
	}
	var id int64
	if r.PathValue("id") != "" {
		var ok bool
		id, ok = pathID(w, r, "id")
		if !ok {
			return
		}
	}
	var result any
	status := http.StatusOK
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if id == 0 {
			before, limit, parseErr := pageParameters(r)
			if parseErr != nil {
				sendError(w, parseErr)
				return
			}
			result, err = store.ListKnowledgeMaterials(r.Context(), user.ID, before, limit, role == "teacher", onlyVideos)
		} else {
			result, err = store.GetKnowledgeMaterial(r.Context(), user.ID, id, onlyVideos)
		}
	case http.MethodPost, http.MethodPut:
		var input db.KnowledgeMaterialInput
		if !readJSON(w, r, &input) {
			return
		}
		var savedID int64
		savedID, err = store.SaveKnowledgeMaterial(r.Context(), user.ID, id, input, nil, onlyVideos)
		result = map[string]int64{"id": savedID}
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
	}
	if errors.Is(err, db.ErrRevisionConflict) {
		sendJSON(w, http.StatusConflict, map[string]string{"error": "Материал уже изменили. Откройте свежую версию и повторите правки."})
		return
	}
	if errors.Is(err, db.ErrValidation) {
		sendJSON(w, http.StatusBadRequest, map[string]string{"error": "Проверьте название, данные экзамена и список действующих учеников. Для видео нужна HTTPS-ссылка."})
		return
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, status, result)
}

func uploadKnowledgeDocument(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions, conversions chan struct{}) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, http.StatusForbidden, map[string]string{"error": "Раздел недоступен для этой роли"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, db.KnowledgeFileLimit+64*1024)
	err = r.ParseMultipartForm(db.KnowledgeFileLimit + 64*1024)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			sendJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Документ должен быть не больше 10 МиБ."})
		} else {
			sendError(w, db.ErrValidation)
		}
		return
	}
	var input db.KnowledgeMaterialInput
	if err := json.Unmarshal([]byte(r.FormValue("metadata")), &input); err != nil {
		sendError(w, db.ErrValidation)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		sendError(w, db.ErrValidation)
		return
	}
	defer file.Close()
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(header.Filename, "\\", "/")))
	extension := strings.ToLower(path.Ext(name))
	contentType := map[string]string{
		".pdf":  "application/pdf",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	}[extension]
	if contentType == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 180 || strings.ContainsFunc(name, unicode.IsControl) {
		sendJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Выберите файл PDF, DOCX или PPTX с корректным именем."})
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, db.KnowledgeFileLimit+1))
	if err != nil {
		sendError(w, err)
		return
	}
	if len(data) > db.KnowledgeFileLimit {
		sendJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Документ должен быть не больше 10 МиБ."})
		return
	}
	select {
	case conversions <- struct{}{}:
		defer func() { <-conversions }()
	default:
		sendJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Подготовка превью занята. Повторите загрузку чуть позже."})
		return
	}
	preview, err := boardhttp.RenderDocumentPreview(r.Context(), data, extension)
	if errors.Is(err, boardhttp.ErrDocumentPreviewUnavailable) {
		log.Printf("база знаний: %v", err)
		sendJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "На сервере недоступны средства подготовки превью."})
		return
	}
	if err != nil {
		sendJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Не удалось создать превью. Проверьте формат файла и отсутствие защиты или внешних вложений."})
		return
	}
	id, err := store.SaveKnowledgeMaterial(r.Context(), user.ID, 0, input,
		&db.KnowledgeDocument{Name: name, MIME: contentType, Original: data, Preview: preview}, false)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func knowledgeDocument(w http.ResponseWriter, r *http.Request, store *db.DB, actor func(*http.Request) (int64, bool), teacher, preview bool) {
	userID, ok := actor(r)
	if !ok {
		sendError(w, errUnauthorized)
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	name, contentType, data, err := store.ReadKnowledgeFile(r.Context(), userID, id, teacher, preview)
	if err != nil {
		sendError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if preview {
		contentType = http.DetectContentType(data)
	} else {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}
