package boardhttp

import (
	"fmt"
	"html"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	nethtml "golang.org/x/net/html"
)

type materialLink struct {
	ImageFile bool   `json:"image_file,omitempty"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Inline    bool   `json:"inline"`
}

type TaskPresentation struct {
	HTML      string         `json:"condition_html,omitempty"`
	Materials []materialLink `json:"materials,omitempty"`
}

func raster(a db.ConditionArtifact) bool {
	switch a.MIME {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return a.Kind == db.ArtifactTypeImage || a.Kind == db.ArtifactTypeAttachment
	default:
		return false
	}
}

// A formula in a sentence stays on its baseline. Standalone scans, charts,
// tables and illustrations retain their readable natural dimensions.
func conditionImageClass(n *nethtml.Node) string {
	// Explicit roles win; the order of HTML attributes carries no semantics.
	for _, a := range n.Attr {
		if a.Key != "class" {
			continue
		}
		classes := strings.Fields(strings.ToLower(a.Val))
		for _, c := range classes {
			switch c {
			case "formula-system", "math-display", "formula-display", "task-formula-system":
				return "task-formula task-formula-system"
			}
		}
		for _, c := range classes {
			switch c {
			case "task-figure", "diagram", "chart":
				return "task-figure"
			case "task-formula", "formula", "math", "tex", "latex":
				return "task-formula"
			}
			if strings.HasPrefix(c, "formula-") {
				return "task-formula"
			}
		}
	}
	altText := ""
	for _, a := range n.Attr {
		if a.Key != "alt" {
			continue
		}
		val := strings.ToLower(strings.TrimSpace(a.Val))
		altText = val
		if val == "pic" || val == "image" {
			return "task-figure"
		}
		for _, token := range []string{"стр.", "рисунок", "диаграмм", "график", "схема", "иллюстрац", "таблица"} {
			if strings.Contains(val, token) {
				return "task-figure"
			}
		}
	}
	for p := n.Parent; p != nil; p = p.Parent {
		switch p.Data {
		case "figure", "body":
			return "task-figure"
		case "p", "li", "div", "td", "th":
			// Text in another line does not make a chart an inline formula.
			// Walk inline wrappers as part of the current line, not as blocks.
			line, target := 0, -1
			text := map[int]bool{}
			var visit func(*nethtml.Node)
			visit = func(cur *nethtml.Node) {
				if cur == n {
					target = line
					return
				}
				if cur.Type == nethtml.TextNode {
					if strings.TrimSpace(cur.Data) != "" {
						text[line] = true
					}
					return
				}
				if cur != p {
					switch cur.Data {
					case "br", "hr", "p", "div", "table", "figure", "ul", "ol", "li":
						line++
						return
					}
				}
				for c := cur.FirstChild; c != nil; c = c.NextSibling {
					visit(c)
				}
			}
			visit(p)
			if target >= 0 && text[target] {
				if strings.ContainsAny(altText, "⎧⎨⎩{") && strings.Count(altText, "\n") >= 1 {
					return "task-formula task-formula-system"
				}
				if altText != "" && !strings.Contains(altText, "\n") {
					return "task-formula task-formula-line"
				}
				return "task-formula"
			}
			return "task-figure"
		}
	}
	return "task-figure"
}

// PresentCondition оставляет только разметку условия и локальные ссылки из БД.
func PresentCondition(condition db.TaskCondition, urlPrefix string) TaskPresentation {
	var result TaskPresentation
	images := make(map[string]materialLink)
	for _, artifact := range condition.Artifacts {
		name := artifact.Name
		if name == "" {
			name = "Рисунок " + strings.TrimPrefix(artifact.Key, "image_")
		}
		link := materialLink{Name: name, URL: urlPrefix + strconv.FormatInt(artifact.ID, 10), Inline: raster(artifact), ImageFile: artifact.Kind == db.ArtifactTypeImage || artifact.Kind == "svg" || strings.HasPrefix(artifact.MIME, "image/")}
		result.Materials = append(result.Materials, link)
		if link.Inline {
			images[artifact.Key] = link
		}
	}
	if condition.HTML == "" {
		return result
	}
	document, err := nethtml.Parse(strings.NewReader(condition.HTML))
	if err != nil {
		return result
	}
	var out strings.Builder
	imageNumber := 0
	usedImages := map[string]bool{}
	var render func(*nethtml.Node)
	render = func(n *nethtml.Node) {
		if n.Type == nethtml.TextNode {
			out.WriteString(html.EscapeString(n.Data))
			return
		}
		tag := ""
		if n.Type == nethtml.ElementNode {
			switch n.Data {
			case "head", "script", "style", "iframe", "object", "template", "svg", "annotation", "annotation-xml":
				return
			case "img":
				imageNumber++
				key := "image_" + strconv.Itoa(imageNumber)
				if image, ok := images[key]; ok {
					usedImages[image.URL] = true
					kind := conditionImageClass(n)
					alt := "Иллюстрация к заданию"
					if strings.Contains(kind, "task-formula") {
						alt = "Формула из условия"
					}
					w, h := 0, 0
					for _, attribute := range n.Attr {
						switch attribute.Key {
						case "alt":
							value := strings.TrimSpace(attribute.Val)
							if value != "" && value != "pic" && value != "image" {
								alt = value
							}
						case "width":
							w, _ = strconv.Atoi(attribute.Val)
						case "height":
							h, _ = strconv.Atoi(attribute.Val)
						}
					}
					size := ""
					if w > 0 && h > 0 && w <= 8192 && h <= 8192 {
						size = fmt.Sprintf(` width="%d" height="%d"`, w, h)
					}
					fmt.Fprintf(&out, `<img src="%s" alt="%s" loading="lazy" class="%s"%s>`, html.EscapeString(image.URL), html.EscapeString(alt), kind, size)
				} else {
					out.WriteString("<span>[Изображение недоступно]</span>")
				}
				return
			case "br", "hr":
				out.WriteString("<" + n.Data + ">")
				return
			case "p", "div", "strong", "b", "em", "i", "u", "sup", "sub", "s", "ul", "ol", "li",
				"pre", "code", "blockquote", "table", "caption", "thead", "tbody", "tfoot", "tr", "th", "td":
				if n.Namespace == "" {
					tag = n.Data
				}
			case "math", "mrow", "mi", "mo", "mn", "mtext", "mfrac", "msqrt", "mroot", "msub", "msup", "msubsup",
				"munder", "mover", "munderover", "mtable", "mtr", "mtd", "semantics":
				if n.Namespace == "math" {
					tag = n.Data
				}
			}
		}
		if tag != "" {
			out.WriteString("<" + tag)
			if tag == "math" {
				for _, attribute := range n.Attr {
					if attribute.Key == "display" && attribute.Val == "block" {
						out.WriteString(` display="block"`)
					}
				}
			}
			if tag == "td" || tag == "th" {
				for _, attribute := range n.Attr {
					if attribute.Key == "colspan" || attribute.Key == "rowspan" {
						if span, err := strconv.Atoi(attribute.Val); err == nil && span > 0 && span <= 100 {
							fmt.Fprintf(&out, ` %s="%d"`, attribute.Key, span)
						}
					}
				}
			}
			out.WriteByte('>')
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			render(child)
		}
		if tag != "" {
			out.WriteString("</" + tag + ">")
		}
	}
	render(document)
	for _, m := range result.Materials {
		if m.Inline && !usedImages[m.URL] {
			fmt.Fprintf(&out, `<img src="%s" alt="%s" loading="lazy" class="task-figure">`, html.EscapeString(m.URL), "Иллюстрация к заданию")
		}
	}
	result.HTML = strings.TrimSpace(out.String())
	return result
}

func (h *Handler) conditionMaterial(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.endpoint(w, r)
	if !ok {
		return
	}
	version := id
	if rawItem := r.PathValue("item_id"); rawItem != "" {
		item, err := strconv.ParseInt(rawItem, 10, 64)
		if err != nil || item <= 0 {
			http.NotFound(w, r)
			return
		}
		version, err = h.store.AttemptItemVersion(r.Context(), actor, id, item)
		if err != nil {
			handleError(w, err)
			return
		}
	} else {
		user, err := h.store.GetUser(r.Context(), actor)
		if err != nil || user.Role != "teacher" {
			http.NotFound(w, r)
			return
		}
	}
	artifactID, err := strconv.ParseInt(r.PathValue("artifact_id"), 10, 64)
	if err != nil || artifactID <= 0 {
		http.NotFound(w, r)
		return
	}
	conditions, err := h.store.TaskConditions(r.Context(), []int64{version})
	if err != nil {
		handleError(w, err)
		return
	}
	for _, artifact := range conditions[version].Artifacts {
		if artifact.ID == artifactID {
			h.serveMaterial(w, r, artifact)
			return
		}
	}
	http.NotFound(w, r)
}

func (h *Handler) serveMaterial(w http.ResponseWriter, r *http.Request, artifact db.ConditionArtifact) {
	local := filepath.FromSlash(artifact.Path)
	if !filepath.IsLocal(local) {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(h.dataRoot)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	file, err := root.Open(local)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	name := filepath.Base(strings.ReplaceAll(artifact.Name, "\\", "/"))
	if name == "." || name == "/" {
		name = filepath.Base(local)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if raster(artifact) {
		w.Header().Set("Content-Type", artifact.MIME)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	http.ServeContent(w, r, name, info.ModTime(), file)
}
