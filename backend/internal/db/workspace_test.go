package db

import (
	"bytes"
	"errors"
	"sync"
	"testing"
)

func TestWorkspaceValidatesContentAndFiles(t *testing.T) {
	t.Run("rejects ragged table", func(t *testing.T) {
		_, err := workspaceContent(WorkspaceInput{
			Kind: "table", Title: "Темы", Content: WorkspaceContent{Rows: [][]string{{"Тема", "Статус"}, {"Функции"}}},
		}, false)
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("rejects HTML disguised as an image", func(t *testing.T) {
		_, _, err := workspaceFileInfo("lesson.png", []byte("<html>hello</html>"))
		if !errors.Is(err, ErrWorkspaceFileFormat) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("rejects an oversized file", func(t *testing.T) {
		_, _, err := workspaceFileInfo("note.pdf", make([]byte, WorkspaceFileLimit+1))
		if !errors.Is(err, ErrWorkspaceFileSize) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestWorkspacePersistenceOwnershipAndRevision(t *testing.T) {
	f := newBlock1Fixture(t)
	owner := f.newUser("teacher", "workspace-owner")
	other := f.newUser("teacher", "workspace-other")
	student := f.newUser("student", "workspace-student")
	original := [][]string{{"Тема", "Статус"}, {"Дроби", "Повторить"}}
	in := WorkspaceInput{Kind: "table", Title: "Урок", Content: WorkspaceContent{Rows: original}}
	saved, err := f.db.CreateWorkspaceItem(f.ctx, owner.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.CreateWorkspaceItem(f.ctx, student.ID, in); !errors.Is(err, ErrNotFound) {
		t.Fatalf("student created a material: %v", err)
	}
	fileBytes := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	file, err := f.db.CreateWorkspaceFile(f.ctx, owner.ID, "Раздатка", "дроби.pdf", fileBytes)
	if err != nil {
		t.Fatal(err)
	}
	page, err := f.db.ListWorkspaceItems(f.ctx, owner.ID, 0, 1)
	if err != nil || len(page) != 1 || page[0].ID != file.ID || page[0].Content != nil {
		t.Fatalf("first page: %+v %v", page, err)
	}
	page, err = f.db.ListWorkspaceItems(f.ctx, owner.ID, file.ID, 1)
	if err != nil || len(page) != 1 || page[0].ID != saved.ID {
		t.Fatalf("second page: %+v %v", page, err)
	}
	page, err = f.db.ListWorkspaceItems(f.ctx, other.ID, 0, 1)
	if err != nil || len(page) != 0 {
		t.Fatalf("foreign list: %+v %v", page, err)
	}
	if _, err = f.db.GetWorkspaceItem(f.ctx, other.ID, saved.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign read: %v", err)
	}
	in.ExpectedRevision = &saved.Revision
	if _, err = f.db.UpdateWorkspaceItem(f.ctx, other.ID, saved.ID, in); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign update: %v", err)
	}
	for _, actor := range []int64{other.ID, student.ID} {
		if _, _, err = f.db.ReadWorkspaceFile(f.ctx, actor, file.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("foreign download by %d: %v", actor, err)
		}
	}
	meta, content, err := f.db.ReadWorkspaceFile(f.ctx, owner.ID, file.ID)
	if err != nil || meta.Name != "дроби.pdf" || meta.MIME != "application/pdf" || !bytes.Equal(content, fileBytes) {
		t.Fatalf("download: %+v %q %v", meta, content, err)
	}
	in.Content.Rows = [][]string{{"Дроби", "Готово"}}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			_, err := f.db.UpdateWorkspaceItem(f.ctx, owner.ID, saved.ID, in)
			results <- err
		})
	}
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrRevisionConflict):
			conflicts++
		default:
			t.Fatal(err)
		}
	}
	reopened, err := f.db.GetWorkspaceItem(f.ctx, owner.ID, saved.ID)
	if err != nil || success != 1 || conflicts != 1 || reopened.Revision != saved.Revision+1 || reopened.Content.Rows[0][1] != "Готово" {
		t.Fatalf("reload: %+v %v, saves=%d conflicts=%d", reopened, err, success, conflicts)
	}
}
