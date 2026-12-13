package boardhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const presentationMIME = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

type presentationRenderer func(context.Context, []byte, int) ([][]byte, error)

func (h *Handler) getPresentation(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.endpoint(w, r)
	if !ok {
		return
	}
	state, err := h.store.GetBoardPresentation(r.Context(), actor, id)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, state)
}

func readPresentation(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != presentationMIME {
		http.Error(w, "Требуется файл PPTX", http.StatusUnsupportedMediaType)
		return "", nil, false
	}
	filename, err := url.PathUnescape(r.Header.Get("X-Presentation-Filename"))
	if err != nil || !db.ValidBoardPresentationFilename(filename) {
		http.Error(w, "Некорректное имя файла PPTX", http.StatusBadRequest)
		return "", nil, false
	}
	if r.ContentLength > db.BoardPresentationFileLimit {
		http.Error(w, "Файл PPTX больше 10 МиБ", http.StatusRequestEntityTooLarge)
		return "", nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, db.BoardPresentationFileLimit)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			http.Error(w, "Файл PPTX больше 10 МиБ", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "Не удалось прочитать PPTX", http.StatusBadRequest)
		}
		return "", nil, false
	}
	return filename, data, true
}

func (h *Handler) attachPresentation(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.endpoint(w, r)
	if !ok || !h.sameOrigin(w, r) {
		return
	}
	state, err := h.store.GetBoardPresentation(r.Context(), actor, id)
	if err != nil {
		handleError(w, err)
		return
	}
	if !state.CanUpload {
		switch {
		case state.Presentation != nil:
			http.Error(w, "На доске уже есть презентация", http.StatusConflict)
		case !state.CanEdit:
			handleError(w, db.ErrAttemptLocked)
		default:
			http.Error(w, "Презентацию прикрепляет преподаватель", http.StatusForbidden)
		}
		return
	}
	layout := r.Header.Get("X-Presentation-Layout")
	if layout == "" {
		layout = db.PresentationSlides
	}
	if layout != db.PresentationSlides && layout != db.PresentationContinuous {
		http.Error(w, "Неизвестный режим презентации", http.StatusBadRequest)
		return
	}
	select {
	case h.presentationSlot <- struct{}{}:
		defer func() { <-h.presentationSlot }()
	default:
		http.Error(w, "Подготовка слайдов занята. Повторите загрузку позже.", http.StatusServiceUnavailable)
		return
	}
	filename, data, ok := readPresentation(w, r)
	if !ok {
		return
	}
	count, err := validatePPTX(data)
	if err != nil {
		http.Error(w, "Не удалось открыть PPTX. Нужна презентация до 30 слайдов без внешних ссылок и встроенных объектов.", http.StatusUnprocessableEntity)
		return
	}
	slides, err := h.renderPresentation(r.Context(), data, count)
	if err != nil {
		switch {
		case errors.Is(err, errPresentationRendererUnavailable):
			log.Printf("доска %d: %v", id, err)
			http.Error(w, "Средства преобразования PPTX недоступны на сервере", http.StatusServiceUnavailable)
		case errors.Is(err, db.ErrBoardFileLimit):
			http.Error(w, "Слайды превышают допустимый размер", http.StatusRequestEntityTooLarge)
		default:
			http.Error(w, "Не удалось подготовить слайды PPTX", http.StatusUnprocessableEntity)
		}
		return
	}
	state, err = h.store.AttachBoardPresentation(r.Context(), actor, id, filename, data, slides, layout)
	if err != nil {
		if errors.Is(err, db.ErrBoardPresentationForbidden) {
			http.Error(w, "Презентацию прикрепляет преподаватель", http.StatusForbidden)
		} else {
			handleError(w, err)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(state)
}

func (h *Handler) selectPresentationSlide(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.endpoint(w, r)
	if !ok || !h.sameOrigin(w, r) {
		return
	}
	var selected struct {
		Slide int `json:"selected_slide"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&selected); err != nil || decoder.Decode(new(any)) != io.EOF {
		handleError(w, db.ErrValidation)
		return
	}
	state, err := h.store.SelectBoardPresentationSlide(r.Context(), actor, id, selected.Slide)
	if err != nil {
		handleError(w, err)
		return
	}
	respond(w, state)
}

func (h *Handler) presentationOriginal(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.endpoint(w, r)
	if !ok {
		return
	}
	name, data, err := h.store.GetBoardPresentationOriginal(r.Context(), actor, id)
	if err != nil {
		handleError(w, err)
		return
	}
	w.Header().Set("Content-Type", presentationMIME)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	_, _ = w.Write(data)
}
