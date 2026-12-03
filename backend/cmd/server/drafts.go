package main

import (
	"fmt"
	"net/http"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/boardhttp"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/worksheetdata"
)

func worksheetDraft(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	w.Header().Set("Cache-Control", "no-store")
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется преподаватель"})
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
	if r.Method == "GET" {
		read := store.GetWorksheetDraft
		if r.URL.Query().Get("view") == "editor" {
			read = store.GetWorksheetEditor
		}
		ws, tasks, err := read(r.Context(), user.ID, id)
		if err != nil {
			sendError(w, err)
			return
		}
		versions := make([]int64, 0, len(tasks))
		for _, task := range tasks {
			versions = append(versions, task.TaskVersionID)
		}
		conditions, err := store.TaskConditions(r.Context(), versions)
		if err != nil {
			sendError(w, err)
			return
		}
		type editorTask struct {
			db.DraftTask
			boardhttp.TaskPresentation
		}
		items := make([]editorTask, 0, len(tasks))
		for _, task := range tasks {
			prefix := fmt.Sprintf("/api/v1/teacher/task-versions/%d/materials/", task.TaskVersionID)
			items = append(items, editorTask{task, boardhttp.PresentCondition(conditions[task.TaskVersionID], prefix)})
		}
		sendJSON(w, 200, struct {
			worksheetdata.WorksheetDTO
			Tasks []editorTask `json:"tasks"`
		}{worksheetdata.ToWorksheetDTO(ws), items})
		return
	}
	var input db.SaveDraftInput
	if !readJSON(w, r, &input) {
		return
	}
	ws, err := store.SaveWorksheetDraft(r.Context(), user.ID, id, input)
	if err != nil {
		sendError(w, err)
		return
	}
	status := 200
	if id == 0 {
		status = 201
	}
	sendJSON(w, status, worksheetdata.ToWorksheetDTO(ws))
}
