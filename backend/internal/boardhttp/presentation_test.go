package boardhttp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/net/websocket"
)

func samplePPTX(t *testing.T, extra map[string]string) []byte {
	t.Helper()
	parts := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
		<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
		</Types>`,
		"_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
		</Relationships>`,
		"ppt/presentation.xml": `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
		<p:sldIdLst><p:sldId id="256"/><p:sldId id="257"/></p:sldIdLst></p:presentation>`,
		"ppt/slides/slide1.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`,
		"ppt/slides/slide2.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`,
	}
	for name, content := range extra {
		parts[name] = content
	}
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for filename, content := range parts {
		part, err := archive.Create(filename)
		checkBoardError(t, err)
		_, err = part.Write([]byte(content))
		checkBoardError(t, err)
	}
	checkBoardError(t, archive.Close())
	return data.Bytes()
}

func TestPresentationRejectsUnsafePackageBeforeConversion(t *testing.T) {
	if count, err := validatePPTX(samplePPTX(t, nil)); err != nil || count != 2 {
		t.Fatalf("valid slides: count=%d, error=%v", count, err)
	}
	for name, content := range map[string]string{
		"../external.xml":        "<x/>",
		"ppt/vbaProject.bin":     "macro",
		"ppt/embeddings/ole.bin": "embedded executable",
		"ppt/evil.xml":           `<!DOCTYPE p [<!ENTITY x SYSTEM "file:///test">]><p>&x;</p>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="r2" Target="//test.invalid/file" TargetMode="External"/></Relationships>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="r2" Target="%2F%2Ftest.invalid/file"/></Relationships>`,
		"ppt/slides/_rels/slide2.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
		<Relationship Id="r2" Target="../../../file"/></Relationships>`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := validatePPTX(samplePPTX(t, map[string]string{name: content})); err == nil {
				t.Fatal("package was accepted")
			}
		})
	}
}

func TestPresentationUploadLimit(t *testing.T) {
	for _, size := range []int{2<<20 + 1, 10 << 20, 10<<20 + 1} {
		for _, chunked := range []bool{false, true} {
			req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(make([]byte, size)))
			req.Header.Set("Content-Type", presentationMIME)
			req.Header.Set("X-Presentation-Filename", "lesson.pptx")
			if chunked {
				req.ContentLength = -1
			}
			rec := httptest.NewRecorder()
			_, data, ok := readPresentation(rec, req)
			if size > 10<<20 {
				if ok || rec.Code != 413 {
					t.Fatalf("accepted %d bytes; chunked=%v", size, chunked)
				}
			} else if !ok || len(data) != size {
				t.Fatalf("rejected %d bytes; chunked=%v", size, chunked)
			}
		}
	}
}

func TestPresentationLargeRaster(t *testing.T) {
	// A dense slide can exceed the normal image upload cap even for a small deck.
	rng := rand.New(rand.NewPCG(123, 456))
	raster := image.NewRGBA(image.Rect(0, 0, 1200, 675))
	for k := 0; k < len(raster.Pix); k += 4 {
		v := rng.Uint32()
		raster.Pix[k], raster.Pix[k+1], raster.Pix[k+2], raster.Pix[k+3] = byte(v), byte(v>>8), byte(v>>16), 255
	}
	var buf bytes.Buffer
	checkBoardError(t, png.Encode(&buf, raster))
	if buf.Len() <= db.BoardFileLimit {
		t.Fatal("test image must exceed the per-image cap")
	}
	limit := db.BoardPresentationRasterLimit / db.BoardPresentationSlideLimit
	data, err := presentationRaster(buf.Bytes(), limit)
	checkBoardError(t, err)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	checkBoardError(t, err)
	if len(data) > limit || cfg.Width != 1200 || cfg.Height != 675 || format != "jpeg" {
		t.Fatalf("bad fallback: %s %dx%d, %d bytes", format, cfg.Width, cfg.Height, len(data))
	}
}

func TestRealPresentationRenderer(t *testing.T) {
	file := os.Getenv("PPTX_REAL_FIXTURE")
	if file == "" {
		t.Skip("set PPTX_REAL_FIXTURE to test LibreOffice + Poppler")
	}
	raw, err := os.ReadFile(file)
	checkBoardError(t, err)
	if len(raw) > db.BoardPresentationFileLimit {
		t.Fatal("fixture exceeds presentation limit")
	}
	count, err := validatePPTX(raw)
	checkBoardError(t, err)
	slides, err := renderPPTX(context.Background(), raw, count)
	checkBoardError(t, err)
	if len(slides) != count {
		t.Fatalf("got %d of %d pages", len(slides), count)
	}
	for i, slide := range slides {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(slide))
		checkBoardError(t, err)
		if cfg.Width < 1 || cfg.Height < 1 || len(slide) > db.BoardFileLimit {
			t.Fatal("invalid rendered page")
		}
		t.Logf("page %d: %s %dx%d, %d bytes", i+1, format, cfg.Width, cfg.Height, len(slide))
	}
}

func TestBoardPresentationAccessAndPersistence(t *testing.T) {
	t.Run("legacy", func(t *testing.T) { checkPresentationAccessAndPersistence(t, false) })
	t.Run("continuous", func(t *testing.T) { checkPresentationAccessAndPersistence(t, true) })
}
func checkPresentationAccessAndPersistence(t *testing.T, continuous bool) {
	dsn := os.Getenv("EDTECH_TEST_DSN")
	if dsn == "" {
		t.Skip("set EDTECH_TEST_DSN for presentation integration")
	}
	config, err := pgxpool.ParseConfig(dsn)
	checkBoardError(t, err)
	if name := config.ConnConfig.Database; name != "edtech_test_db" && !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing to write to non-test database %q", name)
	}
	ctx := context.Background()
	store, err := db.New(ctx, dsn)
	checkBoardError(t, err)
	t.Cleanup(store.Close)
	fixture := newBoardFixture(t, ctx, store)
	actor := func(r *http.Request) (int64, bool) {
		id, err := strconv.ParseInt(r.Header.Get("X-Board-Test-Actor"), 10, 64)
		return id, err == nil
	}
	var raster bytes.Buffer
	checkBoardError(t, png.Encode(&raster, image.NewRGBA(image.Rect(0, 0, 6, 4))))
	renders := 0
	start := func(pool *db.DB) *httptest.Server {
		mux := http.NewServeMux()
		server := httptest.NewUnstartedServer(mux)
		register(mux, pool, actor, "http://"+server.Listener.Addr().String(), "", func(_ context.Context, _ []byte, count int) ([][]byte, error) {
			renders++
			if count != 2 {
				return nil, fmt.Errorf("unexpected slide count %d", count)
			}
			return [][]byte{raster.Bytes(), raster.Bytes()}, nil
		})
		server.Start()
		t.Cleanup(server.Close)
		return server
	}
	server := start(store)
	path := fmt.Sprintf("/api/v1/boards/%d/presentation", fixture.board.ID)
	source := samplePPTX(t, nil)
	request := func(host, method, suffix string, actor int64, origin string, body []byte, want int) *httptest.ResponseRecorder {
		r, err := http.NewRequest(method, host+path+suffix, bytes.NewReader(body))
		checkBoardError(t, err)
		r.Header.Set("X-Board-Test-Actor", strconv.FormatInt(actor, 10))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Presentation-Filename", url.PathEscape("Две страницы.pptx"))
		if method == http.MethodPost {
			r.Header.Set("Content-Type", presentationMIME)
			if continuous {
				r.Header.Set("X-Presentation-Layout", "continuous")
			}
			if suffix == "?invalid" {
				r.Header.Set("X-Presentation-Layout", "unknown")
			}
		} else if method == http.MethodPut {
			r.Header.Set("Content-Type", "application/json")
		}
		client := http.Client{Timeout: 5 * time.Second}
		response, err := client.Do(r)
		checkBoardError(t, err)
		defer response.Body.Close()
		result := httptest.NewRecorder()
		result.HeaderMap = response.Header
		result.Code = response.StatusCode
		_, err = result.Body.ReadFrom(response.Body)
		checkBoardError(t, err)
		if response.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path+suffix, response.StatusCode, want, result.Body)
		}
		return result
	}
	get := func(host string, actor int64) db.BoardPresentationState {
		body := request(host, http.MethodGet, "", actor, "", nil, 200).Body.Bytes()
		var state db.BoardPresentationState
		checkBoardError(t, json.Unmarshal(body, &state))
		return state
	}
	teacher, student, outsider := fixture.teacher, fixture.students[0], fixture.students[1]
	if state := get(server.URL, teacher); !state.CanUpload || !state.CanEdit || state.Presentation != nil {
		t.Fatalf("initial teacher state: %+v", state)
	}
	if state := get(server.URL, student); state.CanUpload || !state.CanEdit || state.Presentation != nil {
		t.Fatalf("initial student state: %+v", state)
	}
	request(server.URL, http.MethodPost, "", teacher, "https://foreign.invalid", source, 403)
	request(server.URL, http.MethodGet, "", outsider, "", nil, 404)
	request(server.URL, http.MethodPost, "", student, server.URL, source, 403)
	request(server.URL, http.MethodPost, "?invalid", teacher, server.URL, source, 400)
	if renders != 0 {
		t.Fatal("unauthorized upload activated the renderer")
	}
	request(server.URL, http.MethodPost, "", teacher, server.URL, source, 201)
	request(server.URL, http.MethodPost, "", teacher, server.URL, source, 409)
	request(server.URL, http.MethodPut, "", student, server.URL, []byte(`{"selected_slide":3}`), 400)
	selection, boards, layout, expectedPages, code := 2, 2, "slides", 1, 200
	if continuous {
		selection, boards, layout, expectedPages, code = 1, 1, "continuous", 2, 400
	}
	request(server.URL, http.MethodPut, "", student, server.URL, []byte(`{"selected_slide":2}`), code)
	state := get(server.URL, teacher)
	if state.CanUpload || !state.CanEdit || state.Presentation == nil || state.Presentation.Filename != "Две страницы.pptx" ||
		state.Presentation.SelectedSlide != selection || len(state.Presentation.Slides) != boards || state.Presentation.Layout != layout || state.Presentation.SlideCount != 2 {
		t.Fatalf("saved presentation: %+v", state)
	}
	boardID := state.Presentation.Slides[selection-1].BoardID
	teacherWS := dialBoard(t, server.URL, boardID, teacher)
	studentWS := dialBoard(t, server.URL, boardID, student)
	for _, connection := range []*websocket.Conn{teacherWS, studentWS} {
		message := receiveBoard(t, connection)
		if message.Type != "snapshot" || len(message.Elements) != expectedPages || !bytes.Contains(message.Elements[0], []byte("pptx-slide-background")) {
			t.Fatalf("initial slide snapshot: %+v", message)
		}
	}
	if continuous {
		if err := store.PutBoardFile(ctx, student, boardID, "pptx-slide-background-27", "image/png", raster.Bytes()); err == nil {
			t.Fatal("ordinary upload claimed a reserved page ID")
		}
		checkBoardError(t, store.PutBoardFile(ctx, student, boardID, "teacher-image", "image/png", raster.Bytes()))
		path2 := fmt.Sprintf("/api/v1/boards/%d/files/pptx-slide-background-2", boardID)
		boardRequest(t, server.URL, http.MethodGet, path2, outsider, "", "", nil, 404)
		boardRequest(t, server.URL, http.MethodGet, path2, student, "", "", nil, 200)
		snap, err := store.GetBoard(ctx, student, boardID)
		checkBoardError(t, err)
		var first, second struct {
			ID, FileID, Index string
			Y, Height         int
			Locked            bool
		}
		checkBoardError(t, json.Unmarshal(snap.Elements[0], &first))
		checkBoardError(t, json.Unmarshal(snap.Elements[1], &second))
		if !first.Locked || !second.Locked || second.Y <= first.Y+first.Height || first.Index >= second.Index || first.FileID == second.FileID {
			t.Fatalf("expected stacked locked pages: %+v %+v", first, second)
		}
		if _, err := store.ApplyBoardOperation(ctx, student, boardID, boardTestOp(1203, 0, second.ID, 1)); err == nil {
			t.Fatal("second background was editable")
		}
	}
	ink := boardTestOp(1201, 0, "pptx-stroke", 12)
	checkBoardError(t, websocket.JSON.Send(studentWS, ink))
	message := boardAck(t, studentWS, ink.ID)
	if message.Error != "" || message.Seq != 1 {
		t.Fatalf("slide annotation did not save: %+v", message)
	}
	received := receiveBoard(t, teacherWS)
	if received.Type != "delta" || len(received.Elements) != 1 || !bytes.Contains(received.Elements[0], []byte("pptx-stroke")) {
		t.Fatalf("teacher did not see annotation: %+v", received)
	}
	teacherWS.Close()
	studentWS.Close()
	background := fmt.Sprintf("/api/v1/boards/%d/files/pptx-slide-background", boardID)
	boardRequest(t, server.URL, http.MethodGet, background, outsider, "", "", nil, 404)
	imageResponse := boardRequest(t, server.URL, http.MethodGet, background, teacher, "", "", nil, 200)
	if !bytes.Equal(imageResponse.Body.Bytes(), raster.Bytes()) {
		t.Fatal("background bytes differ")
	}
	unsupported := boardTestOp(1202, 1, "pptx-slide-background", 15)
	if _, err := store.ApplyBoardOperation(ctx, teacher, boardID, unsupported); err == nil {
		t.Fatal("slide background was editable")
	}
	request(server.URL, http.MethodGet, "/original", outsider, "", nil, 404)
	original := request(server.URL, http.MethodGet, "/original", student, "", nil, 200)
	if !bytes.Equal(original.Body.Bytes(), source) || !strings.HasPrefix(original.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal("original download was altered")
	}
	secondStore, err := db.New(ctx, dsn)
	checkBoardError(t, err)
	defer secondStore.Close()
	second := start(secondStore)
	if got := get(second.URL, student); got.Presentation.SelectedSlide != selection || got.Presentation.Layout != layout || got.Presentation.SlideCount != 2 {
		t.Fatal("selection lost after connection refresh")
	}
	restored, err := secondStore.GetBoard(ctx, student, boardID)
	checkBoardError(t, err)
	if len(restored.Elements) != expectedPages+1 || restored.Seq != 1 {
		t.Fatalf("saved slide scene: %+v", restored)
	}
}
