package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestJournalHTTPDownloadAuthenticatesBrowserCookie(t *testing.T) {
	f := connectedFixture(t)
	registerJournal(f.mux, f.store, f.account.sessions)
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Minute)
	lesson, err := f.store.CreateLesson(ctx, f.teacher.ID, db.LessonInput{Title: "Journal browser download", StudentID: &f.student.ID, StartAt: start, EndAt: start.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.store.Pool.Exec(context.Background(), "DELETE FROM lessons WHERE id=$1", lesson.ID); err != nil {
			t.Error(err)
		}
	})
	original := "%PDF-1.6 test %%EOF"
	base := fmt.Sprintf("/api/v1/teacher/journal/%d/lessons/%d/materials", f.student.ID, lesson.ID)
	request := httptest.NewRequest(http.MethodPost, base+"?shared=1", strings.NewReader(original))
	request.Header.Set("X-Journal-Filename", "%D0%A3%D1%80%D0%BE%D0%BA.pdf")
	request.Header.Set("Authorization", "Bearer "+f.tokens[f.teacher.ID])
	response := httptest.NewRecorder()
	f.mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("upload returned %d: %s", response.Code, response.Body)
	}
	var material db.JournalMaterial
	decoded(t, response, &material)
	if material.Name != "Урок.pdf" || !material.Shared {
		t.Fatalf("uploaded material mismatch: %+v", material)
	}
	download := fmt.Sprintf("/api/v1/journal/materials/%d", material.ID)
	callWithCookie := func(method, path string, user *db.User, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(`{"shared":false}`))
		request.AddCookie(&http.Cookie{Name: "go_session", Value: f.tokens[user.ID]})
		response := httptest.NewRecorder()
		f.mux.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s got %d: %s", method, path, response.Code, response.Body)
		}
		return response
	}
	file := callWithCookie(http.MethodGet, download, f.student, 200)
	if file.Body.String() != original || !strings.HasPrefix(file.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("original or safe download headers differ")
	}
	callWithCookie(http.MethodGet, download, f.peer, 404)
	callWithCookie(http.MethodPut, fmt.Sprintf("%s/%d", base, material.ID), f.teacher, 401)
}
