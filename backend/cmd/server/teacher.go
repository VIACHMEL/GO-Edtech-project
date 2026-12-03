package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/boardhttp"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/teacherdata"
)

func me(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, 200, teacherdata.ToProfileDTO(*user))
}

func teacherList(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	service := teacherdata.NewService(store)
	query := r.URL.Query()
	if r.URL.Path == "/api/v1/teacher/students" {
		data, err := service.GetTeacherStudents(r.Context(), user.ID, query.Get("q"), query.Get("status"))
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, data)
	} else {
		data, err := service.GetTeacherGroups(r.Context(), user.ID, query.Get("q"), query.Get("status"))
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, data)
	}
}

func groupWrite(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	var group *db.Group
	if rawID := r.PathValue("id"); rawID != "" {
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || id <= 0 {
			sendError(w, db.ErrValidation)
			return
		}
		group, err = store.GetGroup(r.Context(), id)
		if err != nil {
			sendError(w, err)
			return
		}
		if group.TeacherID != user.ID || group.Status != "active" {
			sendError(w, db.ErrNotFound)
			return
		}
	}
	if r.Pattern == "POST /api/v1/teacher/groups/{id}/archive" {
		if err := store.ArchiveGroup(r.Context(), group.ID, user.ID); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Method == "DELETE" {
		studentID, err := strconv.ParseInt(r.PathValue("student_id"), 10, 64)
		if err != nil || studentID <= 0 {
			sendError(w, db.ErrValidation)
			return
		}
		if err := store.RemoveGroupMember(r.Context(), group.ID, studentID); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	var input struct {
		Name      string  `json:"name"`
		Subject   *string `json:"subject"`
		StudentID int64   `json:"student_id"`
		Exam      *string `json:"exam"`
		MemberIDs []int64 `json:"member_ids"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		sendError(w, db.ErrValidation)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		sendError(w, db.ErrValidation)
		return
	}
	if r.Method == "POST" && group != nil {
		if input.StudentID <= 0 {
			sendError(w, db.ErrValidation)
			return
		}
		// AddGroupMember checks the active teacher-student link in SQL.
		if err := store.AddGroupMember(r.Context(), group.ID, input.StudentID); err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	status := 200
	if group == nil {
		newGroup := db.NewGroup{TeacherID: user.ID, Name: input.Name, Subject: input.Subject}
		exam := ""
		if input.Exam != nil {
			exam = *input.Exam
		}
		group, err = store.CreateGroupWithMembers(r.Context(), newGroup, exam, input.MemberIDs)
		status = 201
	} else if input.Exam != nil {
		group, err = store.UpdateGroupWithExam(r.Context(), group.ID, user.ID, input.Name, input.Subject, *input.Exam)
	} else {
		group, err = store.UpdateGroup(r.Context(), group.ID, user.ID, input.Name, input.Subject)
	}
	if err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, status, map[string]any{"id": group.ID, "name": group.Name, "subject": group.Subject})
}

func teacherTasks(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	query := r.URL.Query()
	numbers := map[string]int{"limit": 20}
	for _, name := range []string{"year", "task_number", "limit"} {
		if query.Get(name) == "" {
			continue
		}
		value, err := strconv.Atoi(query.Get(name))
		if err != nil || value < 0 || (name == "limit" && (value < 1 || value > 100)) {
			sendError(w, db.ErrValidation)
			return
		}
		numbers[name] = value
	}
	filter := db.TaskFilter{
		Subject:    query.Get("subject"),
		Year:       numbers["year"],
		TaskNumber: numbers["task_number"],
		TaskType:   query.Get("task_type"),
		Limit:      numbers["limit"],
	}
	catalog := query.Get("view") == "catalog"
	var tasks []*db.Task
	var nextBeforeID *int64
	var subtypes []string
	if catalog {
		exactID, exactErr := optionalTaskID(query.Get("id"))
		beforeID, beforeErr := optionalTaskID(query.Get("before_id"))
		exam, difficulty := query.Get("exam_type"), query.Get("difficulty")
		if exactErr != nil || beforeErr != nil || (exam != "" && exam != "oge" && exam != "ege") {
			sendError(w, db.ErrValidation)
			return
		}
		switch difficulty {
		case "", "base", "advanced", "high", "unknown":
		default:
			sendError(w, db.ErrValidation)
			return
		}
		filter.ExamType, filter.Difficulty, filter.Sort = exam, difficulty, query.Get("sort")
		if filter.Subject == "math" && exam == "oge" {
			filter.Subtype = strings.TrimSpace(query.Get("subtype"))
			if utf8.RuneCountInString(filter.Subtype) > 200 {
				sendError(w, db.ErrValidation)
				return
			}
		}
		var page db.TaskCatalogPage
		page, err = store.ListTaskCatalog(r.Context(), filter, exactID, beforeID)
		tasks, nextBeforeID = page.Tasks, page.NextBeforeID
		if err == nil && exactID == 0 && filter.Subject == "math" && exam == "oge" {
			subtypes, err = store.ListOGEMathSubtypes(r.Context(), filter.TaskNumber)
		}
	} else {
		tasks, err = store.ListTasks(r.Context(), filter)
	}
	if err != nil {
		sendError(w, err)
		return
	}
	result, err := publicTasks(r, store, tasks)
	if err != nil {
		sendError(w, err)
		return
	}
	if catalog {
		sendJSON(w, 200, struct {
			Tasks        []map[string]any `json:"tasks"`
			NextBeforeID *int64           `json:"next_before_id"`
			Subtypes     []string         `json:"subtypes,omitempty"`
		}{Tasks: result, NextBeforeID: nextBeforeID, Subtypes: subtypes})
		return
	}
	sendJSON(w, 200, result)
}

func publicTasks(r *http.Request, store *db.DB, tasks []*db.Task) ([]map[string]any, error) {
	versions := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		versions = append(versions, task.CurrentVersionID)
	}
	conditions, err := store.TaskConditions(r.Context(), versions)
	if err != nil {
		return nil, err
	}
	blocks, err := store.TaskRelatedBlocks(r.Context(), tasks)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		// Only public task fields: no answer, solution or parser metadata.
		presentation := boardhttp.PresentCondition(conditions[task.CurrentVersionID],
			fmt.Sprintf("/api/v1/teacher/task-versions/%d/materials/", task.CurrentVersionID))
		card := map[string]any{
			"id": task.ID, "current_version_id": task.CurrentVersionID,
			"subject": task.Subject, "task_number": task.TaskNumber, "year": task.Year,
			"exam_type": task.ExamType, "difficulty": db.TaskDifficulty(task),
			"task_type": task.TaskType, "content_text": task.ContentText,
			"source_site": task.SourceSite, "source_url": task.SourceURL,
			"condition_html": presentation.HTML, "materials": presentation.Materials,
		}
		if block, ok := blocks[task.ID]; ok {
			card["related_block"] = block
		}
		if subtype := db.OGEMathSubtype(task); subtype != "" {
			card["subtype"] = subtype
		}
		result = append(result, card)
	}
	return result, nil
}

func pickTeacherTasks(w http.ResponseWriter, r *http.Request, store *db.DB, sessions *sessions) {
	user, err := currentUser(r, store, sessions)
	if err != nil {
		sendError(w, err)
		return
	}
	if user.Role != "teacher" {
		sendJSON(w, 403, map[string]string{"error": "Требуется роль преподавателя"})
		return
	}
	var input db.TaskPickRequest
	if !readJSON(w, r, &input) {
		return
	}
	groups, err := store.PickTaskGroups(r.Context(), input)
	if err != nil {
		sendError(w, err)
		return
	}
	var tasks []*db.Task
	for _, group := range groups {
		tasks = append(tasks, group.Tasks...)
	}
	public, err := publicTasks(r, store, tasks)
	if err != nil {
		sendError(w, err)
		return
	}
	result := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		result = append(result, map[string]any{
			"task_number": g.TaskNumber, "difficulty": g.Difficulty, "count": g.Count,
			"missing": g.Missing, "tasks": public[:len(g.Tasks)],
		})
		public = public[len(g.Tasks):]
	}
	w.Header().Set("Cache-Control", "no-store")
	sendJSON(w, 200, map[string]any{"groups": result})
}

func optionalTaskID(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, db.ErrValidation
	}
	return id, nil
}
