package boardhttp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

var ErrDocumentPreviewUnavailable = errors.New("document preview tools unavailable")

// RenderDocumentPreview produces a bounded image of the first page or slide.
func RenderDocumentPreview(ctx context.Context, data []byte, extension string) ([]byte, error) {
	if len(data) == 0 || len(data) > db.KnowledgeFileLimit {
		return nil, db.ErrValidation
	}
	filter := ""
	switch extension {
	case ".pdf":
		if !bytes.HasPrefix(data, []byte("%PDF-")) {
			return nil, db.ErrValidation
		}
	case ".docx", ".pptx":
		wordDocument := extension == ".docx"
		contents, err := inspectOfficePackage(data, wordDocument, true)
		if err != nil || (!wordDocument && contents.slideCount == 0) {
			return nil, db.ErrValidation
		}
		filter = "impress_pdf_Export"
		if wordDocument {
			filter = "writer_pdf_Export"
		}
	default:
		return nil, db.ErrValidation
	}
	poppler, err := presentationTool("PPTX_PDFTOPPM", "pdftoppm")
	if err != nil {
		return nil, errors.Join(ErrDocumentPreviewUnavailable, err)
	}
	directory, err := renderTempDir("edtech-knowledge-")
	if err != nil {
		return nil, errors.Join(ErrDocumentPreviewUnavailable, err)
	}
	defer os.RemoveAll(directory)
	input := filepath.Join(directory, "source"+extension)
	if err := os.WriteFile(input, data, 0600); err != nil {
		return nil, errors.Join(ErrDocumentPreviewUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	pdf := filepath.Join(directory, "source.pdf")
	if filter != "" {
		err = convertOfficePDF(ctx, directory, input, "pdf:"+filter+`:{"PageRange":{"type":"string","value":"1"}}`)
		if errors.Is(err, errPresentationRendererUnavailable) {
			return nil, errors.Join(ErrDocumentPreviewUnavailable, err)
		}
		if err != nil {
			return nil, err
		}
	}
	prefix := filepath.Join(directory, "preview")
	if err := runPresentationTool(ctx, directory, poppler, "-png", "-scale-to", "960", "-f", "1", "-l", "1", "-singlefile", pdf, prefix); err != nil {
		return nil, err
	}
	name := prefix + ".png"
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 4<<20 {
		return nil, db.ErrValidation
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return presentationRaster(raw, 2<<20)
}
