package db

import (
	"errors"
	"testing"
)

func TestAvatarAccessAndReplacement(t *testing.T) {
	f := newBlock1Fixture(t)
	teacher := f.newUser("teacher", "Teacher")
	other := f.newUser("teacher", "Other")
	student := f.newUser("student", "Student")
	if _, err := f.db.Pool.Exec(f.ctx, "INSERT INTO teacher_students (teacher_id,student_id,status) VALUES ($1,$2,'active')", teacher.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.SetAvatar(f.ctx, student.ID, -1, []byte("photo")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{student.ID, teacher.ID} {
		if data, err := f.db.AvatarPhoto(f.ctx, id, student.ID); err != nil || string(data) != "photo" {
			t.Fatalf("photo %v %v", data, err)
		}
	}
	if _, err := f.db.AvatarPhoto(f.ctx, other.ID, student.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated teacher: %v", err)
	}
	for _, n := range []int{10, 0} {
		if err := f.db.SetAvatar(f.ctx, student.ID, n, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.AvatarPhoto(f.ctx, teacher.ID, student.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("photo still available")
		}
		u, err := f.db.GetUser(f.ctx, student.ID)
		if err != nil || u.Avatar != n {
			t.Fatalf("avatar %v %v", u, err)
		}
	}
}
