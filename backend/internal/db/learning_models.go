package db

import (
	"errors"
	"time"
)

var (
	ErrWorkClosed        = errors.New("db: assignment closed or unavailable")
	ErrAttemptLocked     = errors.New("db: attempt is not editable")
	ErrRevisionConflict  = errors.New("db: answer revision changed")
	ErrAttemptLimit      = errors.New("db: assignment attempt limit reached")
	ErrIncompleteGrading = errors.New("db: some answers have not been graded")
)

const (
	FeedbackTeacherReview = "teacher_review"
	FeedbackImmediate     = "immediate"
)

type Assignment struct {
	LessonID       *int64
	CanRemind      bool
	MaxAttempts    int
	ID             int64
	WorksheetID    int64
	WorksheetTitle string
	StudentID      int64
	AssignedBy     int64
	GroupID        *int64
	DistributionID string
	DueAt          *time.Time
	Status         string
	AssignedAt     time.Time
	FeedbackMode   string
	Subject        string
	StudentName    string
	AttemptID      *int64
	AttemptStatus  *string
	Progress       *HomeworkProgress
}

type Attempt struct {
	IsLate            bool
	ID                int64
	AssignmentID      int64
	WorksheetID       int64
	AttemptNo         int
	Status            string
	StartedAt         time.Time
	SubmittedAt       *time.Time
	ResultPublishedBy *int64
	ResultPublishedAt *time.Time
}

// AnswerInput currently supports one answer per item. Empty Text clears an answer.
type AnswerInput struct {
	WorksheetItemID  int64
	Text             string
	Data             map[string]any
	ExpectedRevision int
}

type SavedAnswer struct {
	WorksheetItemID int64 `json:"worksheet_item_id"`
	AnswerRevision  int   `json:"answer_revision"`
}

type AnswerGrade struct {
	IsCorrect bool   `json:"is_correct"`
	Score     string `json:"score"`
	Comment   string `json:"comment"`
}

// StudentAnswer deliberately has no internal grading fields or reference answer.
type StudentAnswer struct {
	WorksheetItemID int64          `json:"worksheet_item_id"`
	TaskVersionID   int64          `json:"-"`
	Position        int            `json:"position"`
	Content         string         `json:"content"`
	MaxScore        string         `json:"max_score"`
	Text            string         `json:"answer_text"`
	Data            map[string]any `json:"answer_data,omitempty"`
	AnswerRevision  int            `json:"answer_revision"`
	Result          *AnswerGrade   `json:"result,omitempty"`
}

type TeacherAnswer struct {
	ExamNumber      int
	ExamType        string
	WorksheetItemID int64
	TaskVersionID   int64
	Content         string
	MaxScore        string
	Position        int
	Text            string
	Data            map[string]any
	AnswerRevision  int
	GradeStatus     string
	GradedRevision  *int
	IsCorrect       *bool
	Score           *string
	Comment         string
	ExpectedAnswer  string
	CanAutoGrade    bool
	// -1: no answer, 0: incorrect, 1: correct, nil: pending.
	LiveState *int
}
