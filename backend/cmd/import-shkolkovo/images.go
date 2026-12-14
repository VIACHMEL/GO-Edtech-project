package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func prepareImages(r *record, dir, dataRoot string, write bool) ([]db.TaskArtifact, error) {
	if r.Metadata == nil {
		r.Metadata = map[string]any{}
	}
	// Never trust a ready-made HTML fragment supplied in JSON.
	delete(r.Metadata, "content_html")
	var artifacts []db.TaskArtifact
	for _, prefix := range []string{"", "solution_"} {
		raw, ok := r.Metadata[prefix+"local_images"]
		if !ok {
			continue
		}
		refs, ok := raw.([]any)
		if !ok {
			return nil, errors.New("ожидался список локальных изображений")
		}
		for i, v := range refs {
			ref, ok := v.(string)
			name, err := url.PathUnescape(ref)
			if !ok || err != nil || !filepath.IsLocal(name) || strings.ContainsAny(name, ":\\") {
				return nil, errors.New("недопустимый путь к изображению")
			}
			asset, err := localImage(dir, name, dataRoot, write)
			if err != nil {
				return nil, fmt.Errorf("%slocal_images[%d]: %w", prefix, i, err)
			}
			asset.ArtifactKey = fmt.Sprintf("%simage_%d", prefix, i+1)
			artifacts = append(artifacts, asset)
		}
		delete(r.Metadata, prefix+"local_images")
	}
	if parts, ok := r.Metadata["condition_parts"].([]any); ok {
		var out strings.Builder
		count := 0
		for _, part := range parts {
			switch value := part.(type) {
			case string:
				out.WriteString(html.EscapeString(value))
			case nil:
				count++
				out.WriteString("<img>")
			default:
				return nil, errors.New("неверный фрагмент условия")
			}
		}
		images := 0
		for _, a := range artifacts {
			if strings.HasPrefix(a.ArtifactKey, "image_") {
				images++
			}
		}
		if count != images {
			return nil, errors.New("число иллюстраций не совпадает с условием")
		}
		r.Metadata["content_html"] = "<p>" + out.String() + "</p>"
		delete(r.Metadata, "condition_parts")
	}
	return artifacts, nil
}

func localImage(dir, name, root string, write bool) (a db.TaskArtifact, err error) {
	f, err := os.OpenInRoot(dir, name)
	if err != nil {
		return a, errors.New("нет локального изображения")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 10<<20 {
		return a, errors.New("нужен файл изображения до 10 МБ")
	}
	data, err := io.ReadAll(io.LimitReader(f, (10<<20)+1))
	if err != nil || len(data) > 10<<20 {
		return a, errors.New("ошибка чтения изображения")
	}
	a.Type = db.ArtifactTypeImage
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && config.Width > 0 && config.Height > 0 && int64(config.Width)*int64(config.Height) <= 16000000 {
		if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
			return a, errors.New("повреждённое изображение")
		}
		a.MimeType = "image/" + format
	} else if strings.EqualFold(filepath.Ext(name), ".svg") && staticSVG(data) {
		format = "svg"
		a.Type = db.ArtifactTypeSVG
		a.MimeType = "image/svg+xml"
	} else {
		return a, errors.New("нужен PNG, JPEG, GIF или статический SVG")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	a.Checksum = "sha256:" + digest
	a.OriginalFilename = filepath.Base(name)
	a.FilePath = "shkolkovo/" + digest + "." + format
	a.FileSize = int64(len(data))
	if !write {
		return a, nil
	}
	if !filepath.IsAbs(root) {
		return a, errors.New("задайте абсолютный DATA_ROOT")
	}
	storage, err := os.OpenRoot(root)
	if err != nil {
		return a, err
	}
	defer storage.Close()
	if err := storage.MkdirAll("shkolkovo", 0750); err != nil {
		return a, err
	}
	if old, e := storage.ReadFile(a.FilePath); e == nil && bytes.Equal(data, old) {
		return a, nil
	}
	tmp, err := storage.OpenFile(a.FilePath+".part", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		return a, err
	}
	defer storage.Remove(a.FilePath + ".part")
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		return a, errors.Join(err, closeErr)
	}
	return a, storage.Rename(a.FilePath+".part", a.FilePath)
}

// SVG is retained as a download. It never becomes part of the HTML document.
func staticSVG(data []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	depth, roots := 0, 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			return depth == 0 && roots == 1
		}
		if err != nil {
			return false
		}
		switch node := token.(type) {
		case xml.Directive:
			return false
		case xml.ProcInst:
			if node.Target != "xml" {
				return false
			}
		case xml.StartElement:
			if depth == 0 {
				if node.Name.Local != "svg" {
					return false
				}
				roots++
			}
			depth++
			switch node.Name.Local {
			case "svg", "g", "defs", "use", "title", "desc", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "text", "tspan", "clipPath", "mask", "linearGradient", "radialGradient", "stop", "symbol":
			default:
				return false
			}
			for _, attr := range node.Attr {
				key, value := strings.ToLower(attr.Name.Local), strings.ToLower(strings.TrimSpace(attr.Value))
				if strings.HasPrefix(key, "on") || key == "base" || (key == "href" && !strings.HasPrefix(value, "#")) || strings.Contains(value, "javascript:") || strings.Contains(value, "@import") || strings.Contains(value, "url(") && !strings.HasPrefix(value, "url(#") {
					return false
				}
			}
		case xml.EndElement:
			depth--
		}
	}
}
