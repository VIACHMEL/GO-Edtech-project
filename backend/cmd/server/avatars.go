package main

import (
	"bytes"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func avatarPhoto(data []byte) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16<<20 {
		return nil, db.ErrValidation
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, db.ErrValidation
	}
	side := min(cfg.Width, cfg.Height)
	size := min(side, 256)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	// Centre crop and flatten transparent pixels onto white. Never store the original.
	for y := range size {
		for x := range size {
			r, g, b, a := src.At((cfg.Width-side)/2+x*side/size, (cfg.Height-side)/2+y*side/size).RGBA()
			i := dst.PixOffset(x, y)
			dst.Pix[i] = byte((r + 65535 - a) >> 8)
			dst.Pix[i+1] = byte((g + 65535 - a) >> 8)
			dst.Pix[i+2] = byte((b + 65535 - a) >> 8)
			dst.Pix[i+3] = 255
		}
	}
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 90})
	return buf.Bytes(), err
}

func avatarHandler(w http.ResponseWriter, r *http.Request, store *db.DB, s *sessions) {
	user, err := currentUser(r, store, s)
	if err != nil {
		sendError(w, err)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		owner, err := strconv.ParseInt(r.PathValue("owner"), 10, 64)
		if err != nil || owner <= 0 {
			sendError(w, db.ErrNotFound)
			return
		}
		photo, err := store.AvatarPhoto(r.Context(), user.ID, owner)
		if err != nil {
			sendError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Write(photo)
		return
	}
	avatar := -1
	var photo []byte
	if r.Method == http.MethodPut {
		var input struct {
			Preset *int `json:"preset"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Preset == nil || *input.Preset < 0 || *input.Preset > 10 {
			sendError(w, db.ErrValidation)
			return
		}
		avatar = *input.Preset
	} else {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
		if err != nil {
			sendJSON(w, 413, map[string]string{"error": "Выберите фото до 5 МБ."})
			return
		}
		photo, err = avatarPhoto(data)
		if err != nil {
			sendJSON(w, 400, map[string]string{"error": "Выберите исправное фото JPEG или PNG до 16 мегапикселей."})
			return
		}
	}
	if err := store.SetAvatar(r.Context(), user.ID, avatar, photo); err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, map[string]int{"avatar": avatar})
}
