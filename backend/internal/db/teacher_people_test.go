package db

import (
	"errors"
	"fmt"
	"testing"
)

func TestTeacherCardSettingsAndGroupAtomicity(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "Teacher")
	other := f.newUser("teacher", "Other")
	unlinked := f.newUser("student", "Unlinked")
	username := fmt.Sprintf("card-%d", f.stamp)
	input := NewUser{Role: "student", Name: "Student", Email: username + "@local.test", Username: username, PasswordHash: "test-hash"}
	student, err := f.db.CreateTeacherStudent(f.ctx, teacher.ID, input, StudentCardSettings{Telegram: " @demo ", Note: "First"})
	if err != nil {
		t.Fatal(err)
	}
	f.userIDs = append(f.userIDs, student.ID)
	if _, err := f.db.GetStudentCard(f.ctx, other.ID, student.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider read: %v", err)
	}
	note, color := "Second", "lilac"
	card, err := f.db.UpdateStudentCard(f.ctx, teacher.ID, student.ID, StudentCardPatch{Note: &note, AvatarColor: &color})
	if err != nil || card.Telegram != "@demo" || card.Note != note || card.AvatarColor != color || card.NoteUpdatedAt == nil {
		t.Fatalf("settings PATCH: %+v, %v", card, err)
	}
	stamp := *card.NoteUpdatedAt
	card, err = f.db.UpdateStudentCard(f.ctx, teacher.ID, student.ID, StudentCardPatch{AvatarColor: &color})
	if err != nil || card.NoteUpdatedAt == nil || !card.NoteUpdatedAt.Equal(stamp) {
		t.Fatalf("contact edit changed the note date: %+v, %v", card, err)
	}
	if err := f.db.LinkTeacherStudent(f.ctx, other.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	if card, err := f.db.GetStudentCard(f.ctx, other.ID, student.ID); err != nil || card != (StudentCardSettings{}) {
		t.Fatalf("teacher-specific fields leaked: %+v, %v", card, err)
	}
	roster, err := f.db.ListTeacherStudentsPage(f.ctx, teacher.ID, "@demo", "active")
	if err != nil || len(roster.Students) != 1 || roster.Students[0].Username != username || roster.Students[0].AvatarColor != color {
		t.Fatalf("roster by Telegram: %+v, %v", roster, err)
	}
	groupInput := NewGroup{TeacherID: teacher.ID, Name: "Group"}
	if _, err := f.db.CreateGroupWithMembers(f.ctx, groupInput, "ege", []int64{student.ID, unlinked.ID}); !errors.Is(err, ErrValidation) {
		t.Fatalf("unlinked group member: %v", err)
	}
	if groups, err := f.db.ListTeacherGroupViews(f.ctx, teacher.ID); err != nil || len(groups) != 0 {
		t.Fatalf("failed creation left a group: %+v, %v", groups, err)
	}
	group, err := f.db.CreateGroupWithMembers(f.ctx, groupInput, "ege", []int64{student.ID, student.ID})
	if err != nil {
		t.Fatal(err)
	}
	groups, err := f.db.ListTeacherGroupViews(f.ctx, teacher.ID)
	if err != nil || len(groups) != 1 || groups[0].ID != group.ID || groups[0].Exam != "ege" || len(groups[0].Members) != 1 {
		t.Fatalf("group with initial members: %+v, %v", groups, err)
	}
	if _, err := f.db.ListGroupWork(f.ctx, teacher.ID, group.ID); err != nil {
		t.Fatalf("group work query: %v", err)
	}
	if _, err := f.db.ListTeacherBoardCards(f.ctx, teacher.ID, &student.ID, nil); err != nil {
		t.Fatalf("student boards query: %v", err)
	}
	if err := f.db.UnlinkTeacherStudent(f.ctx, teacher.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.UpdateStudentCard(f.ctx, teacher.ID, student.ID, StudentCardPatch{Note: &note}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update after revoke: %v", err)
	}
}
