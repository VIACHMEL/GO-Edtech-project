package boardhttp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

const (
	pptxArchiveLimit       = 96 << 20
	pptxPartLimit          = 2048
	pptxNamespace          = "http://schemas.openxmlformats.org/presentationml/2006/main"
	pptxStrictNamespace    = "http://purl.oclc.org/ooxml/presentationml/main"
	pptxPresentationType   = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	pptxRelationsNamespace = "http://schemas.openxmlformats.org/package/2006/relationships"
	pptxTypesNamespace     = "http://schemas.openxmlformats.org/package/2006/content-types"
)

var errPresentationRendererUnavailable = errors.New("PPTX rendering tools are unavailable")

type officeContents struct {
	slideCount          int
	hasPresentation     bool
	hasPresentationType bool
	hasRootRelationship bool
	wordDocument        bool
	previewOnly         bool
}

func validatePPTX(data []byte) (int, error) {
	contents, err := inspectOfficePackage(data, false, false)
	if err != nil || contents.slideCount < 1 || contents.slideCount > db.BoardPresentationSlideLimit {
		return 0, db.ErrValidation
	}
	return contents.slideCount, nil
}

func inspectOfficePackage(data []byte, wordDocument, previewOnly bool) (officeContents, error) {
	contents := officeContents{wordDocument: wordDocument, previewOnly: previewOnly}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > pptxPartLimit {
		return contents, db.ErrValidation
	}
	seen := map[string]bool{}
	var size uint64
	for _, file := range archive.File {
		name := strings.TrimSuffix(file.Name, "/")
		lower := strings.ToLower(name)
		if name == "." || !utf8.ValidString(name) || !filepath.IsLocal(name) || path.Clean(name) != name ||
			strings.ContainsAny(name, `\:`) || strings.ContainsFunc(name, unicode.IsControl) ||
			seen[lower] || file.Flags&1 != 0 || !safePresentationPart(lower) {
			return contents, db.ErrValidation
		}
		seen[lower] = true
		if file.FileInfo().IsDir() {
			continue
		}
		if !file.Mode().IsRegular() || file.UncompressedSize64 > pptxArchiveLimit-size {
			return contents, db.ErrValidation
		}
		size += file.UncompressedSize64
		if err := contents.inspect(file); err != nil {
			return contents, db.ErrValidation
		}
	}
	if !contents.hasPresentation || !contents.hasPresentationType || !contents.hasRootRelationship {
		return contents, db.ErrValidation
	}
	return contents, nil
}

func safePresentationPart(name string) bool {
	return !strings.HasPrefix(name, "ppt/embeddings/") &&
		!strings.HasPrefix(name, "ppt/activex/") &&
		!strings.HasPrefix(name, "word/embeddings/") &&
		!strings.HasPrefix(name, "word/activex/") &&
		!strings.Contains(name, "vbaproject") &&
		!strings.HasSuffix(name, ".svg") &&
		!strings.HasSuffix(name, ".svgz")
}

func (contents *officeContents) inspect(file *zip.File) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	limited := &io.LimitedReader{R: reader, N: int64(file.UncompressedSize64) + 1}
	lower := strings.ToLower(file.Name)
	if !strings.HasSuffix(lower, ".xml") && !strings.HasSuffix(lower, ".rels") {
		if _, err := io.Copy(io.Discard, limited); err != nil {
			return err
		}
		if limited.N != 1 {
			return db.ErrValidation
		}
		return nil
	}
	decoder := xml.NewDecoder(limited)
	var stack []xml.Name
	roots := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF && len(stack) == 0 && limited.N == 1 && roots == 1 {
			return nil
		}
		if err != nil {
			return db.ErrValidation
		}
		switch value := token.(type) {
		case xml.Directive:
			return db.ErrValidation
		case xml.StartElement:
			if len(stack) >= 128 {
				return db.ErrValidation
			}
			if len(stack) == 0 {
				roots++
			}
			if err := contents.inspectElement(file.Name, value, stack); err != nil {
				return err
			}
			stack = append(stack, value.Name)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
}

func (contents *officeContents) inspectElement(part string, element xml.StartElement, stack []xml.Name) error {
	namespace, name := element.Name.Space, element.Name.Local
	mainPart, contentType := "ppt/presentation.xml", pptxPresentationType
	if contents.wordDocument {
		mainPart = "word/document.xml"
		contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	}
	if strings.HasSuffix(strings.ToLower(part), ".rels") && name == "Relationship" {
		target, mode := xmlAttr(element, "Target"), xmlAttr(element, "TargetMode")
		parsed, err := url.Parse(target)
		if namespace != pptxRelationsNamespace || err != nil {
			return db.ErrValidation
		}
		relationship := xmlAttr(element, "Type")
		if contents.previewOnly && mode == "External" && strings.HasSuffix(relationship, "/hyperlink") &&
			(parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil {
			return nil
		}
		if parsed.Scheme != "" || parsed.Host != "" ||
			!safePresentationTarget(part, parsed.Path) || (mode != "" && mode != "Internal") {
			return db.ErrValidation
		}
		if part == "_rels/.rels" && strings.HasSuffix(relationship, "/officeDocument") &&
			strings.TrimPrefix(parsed.Path, "/") == mainPart {
			contents.hasRootRelationship = true
		}
	}
	if part == "[Content_Types].xml" && namespace == pptxTypesNamespace && name == "Override" &&
		xmlAttr(element, "PartName") == "/"+mainPart && xmlAttr(element, "ContentType") == contentType {
		contents.hasPresentationType = true
	}
	if contents.wordDocument && part == mainPart && len(stack) == 0 && name == "document" &&
		(namespace == "http://schemas.openxmlformats.org/wordprocessingml/2006/main" || namespace == "http://purl.oclc.org/ooxml/wordprocessingml/main") {
		contents.hasPresentation = true
	}
	if !contents.wordDocument && part == mainPart && (namespace == pptxNamespace || namespace == pptxStrictNamespace) {
		if len(stack) == 0 && name == "presentation" {
			contents.hasPresentation = true
		}
		if len(stack) == 2 && stack[0].Local == "presentation" && stack[1].Local == "sldIdLst" && name == "sldId" {
			contents.slideCount++
		}
	}
	return nil
}

func safePresentationTarget(part, target string) bool {
	if target == "" || strings.HasPrefix(target, "//") || strings.ContainsAny(target, `\:`) ||
		strings.ContainsFunc(target, unicode.IsControl) {
		return false
	}
	directory := ""
	if index := strings.LastIndex(part, "/_rels/"); index >= 0 && !strings.HasPrefix(target, "/") {
		directory = part[:index]
	}
	resolved := path.Join(directory, strings.TrimPrefix(target, "/"))
	return resolved != "." && filepath.IsLocal(resolved)
}

func xmlAttr(element xml.StartElement, key string) string {
	for _, attr := range element.Attr {
		if attr.Name.Space == "" && attr.Name.Local == key {
			return attr.Value
		}
	}
	return ""
}

func presentationTool(key, fallback string) (string, error) {
	executable := strings.TrimSpace(os.Getenv(key))
	if executable != "" && !filepath.IsAbs(executable) {
		return "", fmt.Errorf("%w: %s requires an absolute path", errPresentationRendererUnavailable, key)
	}
	candidates := []string{executable}
	if executable == "" {
		candidates = []string{fallback}
		if runtime.GOOS == "windows" && key == "PPTX_SOFFICE" {
			// Prefer the console launcher so Go can wait for the conversion.
			candidates = []string{"soffice.com"}
			for _, name := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
				if base := os.Getenv(name); filepath.IsAbs(base) {
					candidates = append(candidates, filepath.Join(base, "LibreOffice", "program", "soffice.com"))
				}
			}
			candidates = append(candidates, fallback)
		} else if runtime.GOOS == "linux" && key == "PPTX_SOFFICE" {
			candidates = append(candidates, "libreoffice")
		}
	}
	for _, candidate := range candidates {
		if resolved, err := exec.LookPath(candidate); err == nil && filepath.IsAbs(resolved) {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("%w: %s (%s)", errPresentationRendererUnavailable, fallback, key)
}

func presentationProfileURL(directory string) string {
	value := filepath.ToSlash(directory)
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return (&url.URL{Scheme: "file", Path: value}).String()
}

func runPresentationTool(ctx context.Context, directory, executable string, args ...string) error {
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = directory
	command.Env = append(os.Environ(), "TMPDIR="+directory, "TMP="+directory, "TEMP="+directory)
	command.WaitDelay = time.Second
	if err := command.Run(); err != nil {
		return fmt.Errorf("presentation conversion: %w", err)
	}
	return nil
}

// Keep text-heavy pages lossless. Re-encode dense photographic pages only
// when they would exceed the per-image or whole-deck budget. The original
// PPTX and the canvas dimensions are unchanged.
func presentationRaster(raw []byte, limit int) ([]byte, error) {
	if len(raw) <= limit {
		return raw, nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width > 1200 || cfg.Height > 1200 {
		return nil, db.ErrValidation
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, db.ErrValidation
	}
	for _, q := range []int{90, 75, 60} {
		var encoded bytes.Buffer
		if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		if encoded.Len() <= limit {
			return encoded.Bytes(), nil
		}
	}
	return nil, db.ErrBoardFileLimit
}

func renderTempDir(prefix string) (string, error) {
	tmpDir := strings.TrimSpace(os.Getenv("PPTX_TMPDIR"))
	if tmpDir != "" && !filepath.IsAbs(tmpDir) {
		return "", errPresentationRendererUnavailable
	}
	directory, err := os.MkdirTemp(tmpDir, prefix)
	if err != nil {
		return "", errPresentationRendererUnavailable
	}
	return directory, nil
}

func convertOfficePDF(ctx context.Context, directory, input, filter string) error {
	soffice, err := presentationTool("PPTX_SOFFICE", "soffice")
	if err != nil {
		return err
	}
	profile := filepath.Join(directory, "profile")
	user := filepath.Join(profile, "user")
	if err := os.MkdirAll(user, 0700); err != nil {
		return errPresentationRendererUnavailable
	}
	settings := `<?xml version="1.0" encoding="UTF-8"?>
<oor:items xmlns:oor="http://openoffice.org/2001/registry">
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="MacroSecurityLevel" oor:op="fuse"><value>3</value></prop></item>
</oor:items>`
	if err := os.WriteFile(filepath.Join(user, "registrymodifications.xcu"), []byte(settings), 0600); err != nil {
		return errPresentationRendererUnavailable
	}
	return runPresentationTool(ctx, directory, soffice, "-env:UserInstallation="+presentationProfileURL(profile),
		"--headless", "--norestore", "--nodefault", "--nofirststartwizard", "--convert-to", filter, "--outdir", directory, input)
}

func renderPPTX(ctx context.Context, data []byte, count int) ([][]byte, error) {
	if count < 1 || count > db.BoardPresentationSlideLimit || len(data) > db.BoardPresentationFileLimit {
		return nil, db.ErrValidation
	}
	poppler, err := presentationTool("PPTX_PDFTOPPM", "pdftoppm")
	if err != nil {
		return nil, err
	}
	directory, err := renderTempDir("edtech-pptx-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	input := filepath.Join(directory, "source.pptx")
	if err := os.WriteFile(input, data, 0600); err != nil {
		return nil, errPresentationRendererUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	err = convertOfficePDF(ctx, directory, input, `pdf:impress_pdf_Export:{"ExportHiddenSlides":{"type":"boolean","value":"true"}}`)
	if err != nil {
		return nil, err
	}
	err = runPresentationTool(ctx, directory, poppler, "-png", "-scale-to", "1200", "-f", "1",
		"-l", strconv.Itoa(count+1), filepath.Join(directory, "source.pdf"), filepath.Join(directory, "slide"))
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(directory, "slide-*.png"))
	if err != nil || len(files) != count {
		return nil, db.ErrValidation
	}
	slides := make([][]byte, 0, count)
	limit := min(db.BoardFileLimit, db.BoardPresentationRasterLimit/count)
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := os.Stat(file)
		if err != nil {
			return nil, err
		}
		// Poppler emits an RGB PNG bounded by the 1200 px side limit.
		if !info.Mode().IsRegular() || info.Size() > 6<<20 {
			return nil, db.ErrBoardFileLimit
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		page, err := presentationRaster(data, limit)
		if err != nil {
			return nil, err
		}
		slides = append(slides, page)
	}
	return slides, nil
}
