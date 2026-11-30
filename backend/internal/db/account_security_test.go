package db

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestUsernameReservesLegacyAliasesSQLIntegration(t *testing.T) {
	f := newBlock1Fixture(t)
	alias := fmt.Sprintf("local-%d", f.stamp)
	legacy, err := f.db.CreateUser(f.ctx, NewUser{Email: alias + "@local.test", Name: "Legacy", Role: "student", PasswordHash: "test"})
	if err != nil {
		t.Fatal(err)
	}
	f.userIDs = append(f.userIDs, legacy.ID)
	other := f.newUser("student", "Other")
	if _, err := f.db.UpdateAccountSettings(f.ctx, other.ID, other.AuthVersion, &alias, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("legacy alias not reserved: %v", err)
	}
	username := fmt.Sprintf("New-%d", f.stamp)
	if _, err := f.db.UpdateAccountSettings(f.ctx, legacy.ID, legacy.AuthVersion, &username, nil); err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{username, alias, legacy.Email} {
		got, err := f.db.GetUserForLogin(f.ctx, login)
		if err != nil || got.ID != legacy.ID {
			t.Fatalf("login %q resolved to %+v: %v", login, got, err)
		}
	}
}

func TestTelegramBindingIsUniqueAndProofIsSingleUseSQLIntegration(t *testing.T) {
	f := newBlock1Fixture(t)
	student := f.newUser("student", "Student")
	other := f.newUser("student", "Other")
	proof := func(label string) TelegramProof {
		hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", label, f.stamp)))
		return TelegramProof{ID: f.stamp, Hash: hash[:], ExpiresAt: time.Now().Add(time.Minute), Username: "signed_handle"}
	}
	if _, err := f.db.LoginTelegram(f.ctx, proof("unlinked")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unlinked Telegram ID could log in: %v", err)
	}
	link := proof("link")
	if _, err := f.db.LinkTelegram(f.ctx, student.ID, student.AuthVersion, link); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.LoginTelegram(f.ctx, link); !errors.Is(err, ErrValidation) {
		t.Fatalf("reused Telegram proof after linking: %v", err)
	}
	if _, err := f.db.LinkTelegram(f.ctx, other.ID, other.AuthVersion, proof("duplicate")); !errors.Is(err, ErrConflict) {
		t.Fatalf("Telegram ID linked to a second account: %v", err)
	}
	login := proof("login")
	got, err := f.db.LoginTelegram(f.ctx, login)
	if err != nil || got.ID != student.ID {
		t.Fatalf("Telegram ID resolved to %+v: %v", got, err)
	}
	if _, err := f.db.LoginTelegram(f.ctx, login); !errors.Is(err, ErrValidation) {
		t.Fatalf("reused Telegram proof after login: %v", err)
	}
}

func TestTelegramRemindersRequireStudentConsentSQLIntegration(t *testing.T) {
	f := newBlock1Fixture(t)
	student := f.newUser("student", "Student")
	teacher := f.newUser("teacher", "Teacher")
	other := f.newUser("teacher", "Other")
	if err := f.db.LinkTeacherStudent(f.ctx, teacher.ID, student.ID); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(fmt.Sprint(f.stamp)))
	proof := TelegramProof{ID: f.stamp, Hash: hash[:], ExpiresAt: time.Now().Add(time.Minute)}
	if _, err := f.db.LinkTelegram(f.ctx, student.ID, student.AuthVersion, proof); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.GetStudentTelegramForTeacher(f.ctx, teacher.ID, student.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Telegram reminders enabled without student consent: %v", err)
	}
	if _, err := f.db.UpdateAccountSettings(f.ctx, student.ID, student.AuthVersion, nil, new(true)); err != nil {
		t.Fatal(err)
	}
	if id, err := f.db.GetStudentTelegramForTeacher(f.ctx, teacher.ID, student.ID); err != nil || id != proof.ID {
		t.Fatalf("consenting student Telegram recipient: %d, %v", id, err)
	}
	if _, err := f.db.GetStudentTelegramForTeacher(f.ctx, other.ID, student.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated teacher received Telegram recipient: %v", err)
	}
}

func TestPasswordResetSingleUseAndRevokesAccessSQLIntegration(t *testing.T) {
	f := newBlock1Fixture(t)
	user := f.newUser("teacher", "Teacher")
	hash := fmt.Sprint(f.stamp)
	if _, err := f.db.IssuePasswordReset(f.ctx, user.Email, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.IssuePasswordReset(f.ctx, user.Email, hash+"next"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("could immediately reissue a reset: %v", err)
	}
	if err := f.db.ConsumePasswordReset(f.ctx, hash, "new-password-hash"); err != nil {
		t.Fatal(err)
	}
	if err := f.db.ConsumePasswordReset(f.ctx, hash, "used-again"); !errors.Is(err, ErrValidation) {
		t.Fatalf("password reset consumed twice: %v", err)
	}
	got, err := f.db.GetUserCredentials(f.ctx, user.ID)
	if err != nil || got.PasswordHash != "new-password-hash" || got.AuthVersion == user.AuthVersion {
		t.Fatalf("password reset didn't rotate credentials: %+v, %v", got, err)
	}
}

func TestUpdateUserNamePreservesGradeSQLIntegration(t *testing.T) {
	f := newBlock1Fixture(t)
	user := f.newUser("student", "Student")
	if _, err := f.db.UpdateUserProfile(f.ctx, user.ID, user.Name, new(int16(11))); err != nil {
		t.Fatal(err)
	}
	got, err := f.db.UpdateUserName(f.ctx, user.ID, "Updated")
	if err != nil || got.Name != "Updated" || got.Grade == nil || *got.Grade != 11 {
		t.Fatalf("name update did not preserve grade: %+v, %v", got, err)
	}
}
