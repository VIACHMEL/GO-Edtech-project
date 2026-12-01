---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-01
---

# Структуры данных


[[Backend 00 — Начало|К началу]] · [[Backend 13 — Исходники и функции|Файлы и функции]] · [[Backend 14 — Справочник API|Все маршруты]]

Это справочник **точных объявлений**, а не дополнительная схема БД. Типы извлечены через Go AST; форматирование нормализовано go/format, поля/теги сохранены. Подробнее о поведении — ссылка «Разбор» у каждого файла.

`json:"-"` исключает поле из JSON; `omitempty` позволяет опустить нулевое/пустое; `*T` допускает отсутствие/null; `json.RawMessage` хранит уже закодированный JSON. Поля без тега во внутренних моделях не означают, что всю модель безопасно выдавать наружу: для этого существуют проекции и DTO.

## cmd/import-shkolkovo/main.go

[Исходник](../../../backend/cmd/import-shkolkovo/main.go) · Разбор: [[Backend 10 — Импорт заданий]].

### record

```go
type record struct {
	SourceURL   string         `json:"source_url"`
	SourceSite  string         `json:"source_site"`
	Subject     string         `json:"subject"`
	ExamType    string         `json:"exam_type"`
	TaskNumber  int            `json:"task_number"`
	TaskType    string         `json:"task_type"`
	ContentText string         `json:"content_text"`
	Answer      string         `json:"answer"`
	Solution    string         `json:"solution"`
	Metadata    map[string]any `json:"metadata"`
}
```

## cmd/kompege/assets.go

[Исходник](../../../backend/cmd/kompege/assets.go) · Разбор: [[Backend 10 — Импорт заданий]].

### taskMaterial

```go
type taskMaterial struct {
	key, kind, source, name, filePath, mime, checksum string
	size                                              int64
}
```

## cmd/kompege/content.go

[Исходник](../../../backend/cmd/kompege/content.go) · Разбор: [[Backend 10 — Импорт заданий]].

### TableCell

```go
type TableCell struct {
	Text    string `json:"text"`
	Colspan int    `json:"colspan"`
	Rowspan int    `json:"rowspan"`
	Header  bool   `json:"header"`
}
```

### TableData

```go
type TableData struct {
	Rows [][]TableCell `json:"rows"`
}
```

## cmd/kompege/main.go

[Исходник](../../../backend/cmd/kompege/main.go) · Разбор: [[Backend 10 — Импорт заданий]].

### KompegeTask

```go
type KompegeTask struct {
	ID         int               `json:"taskId"`
	Number     int               `json:"number"`
	Hidden     bool              `json:"hide"`
	Text       string            `json:"text"`
	Key        string            `json:"key"`
	Difficulty int               `json:"difficulty"`
	SolveText  string            `json:"solve_text"`
	SubTasks   []SubTask         `json:"subTask"`
	Files      []json.RawMessage `json:"files"`
	Comment    string            `json:"comment"`
	UserID     string            `json:"user_id"`
	Table      json.RawMessage   `json:"table"`
}
```

### SubTask

```go
type SubTask struct {
	Number     int             `json:"number"`
	Text       string          `json:"text"`
	Key        string          `json:"key"`
	Difficulty *int            `json:"difficulty"`
	Table      json.RawMessage `json:"table"`
}
```

### taskHTTPError

```go
type taskHTTPError struct{ Code int }
```

### taskDecodeError

```go
type taskDecodeError struct{ Err error }
```

## cmd/server/account_api.go

[Исходник](../../../backend/cmd/server/account_api.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]].

### accountAPI

```go
type accountAPI struct {
	store     *db.DB
	sessions  *sessions
	telegram  *telegramClient
	mail      *resetMailer
	mailSlots chan struct{}
	mu        sync.Mutex
	reminders map[int64]time.Time
}
```

## cmd/server/auth.go

[Исходник](../../../backend/cmd/server/auth.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]].

### session

```go
type session struct {
	userID      int64
	authVersion int64
	expires     time.Time
}
```

### sessions

```go
type sessions struct {
	mu     sync.Mutex
	values map[string]session
}
```

## cmd/server/mail.go

[Исходник](../../../backend/cmd/server/mail.go) · Разбор: [[Backend 11 — Telegram и почта]].

### resetMailer

```go
type resetMailer struct {
	host, address, username, password string
	from                              *mail.Address
	baseURL                           *url.URL
	implicitTLS                       bool
	tlsConfig                         *tls.Config
}
```

## cmd/server/telegram.go

[Исходник](../../../backend/cmd/server/telegram.go) · Разбор: [[Backend 11 — Telegram и почта]].

### telegramClient

```go
type telegramClient struct {
	token, username, baseURL string
	client                   *http.Client
}
```

### telegramLogin

```go
type telegramLogin struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	PhotoURL  string `json:"photo_url,omitempty"`
	AuthDate  int64  `json:"auth_date"`
	Hash      string `json:"hash"`
}
```

## internal/boardhttp/handler.go

[Исходник](../../../backend/internal/boardhttp/handler.go) · Разбор: [[Backend 08 — Доска и синхронизация]].

### Actor

```go
type Actor func(*http.Request) (int64, bool)
```

### Handler

```go
type Handler struct {
	store    *db.DB
	actor    Actor
	origin   string
	dataRoot string
	rooms    rooms
}
```

### boardRef

```go
type boardRef struct {
	ID   int64  `json:"id"`
	Path string `json:"ws_path"`
}
```

### solveTask

```go
type solveTask struct {
	TaskPresentation
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	Kind     string    `json:"kind"`
	Prompt   string    `json:"prompt"`
	Answer   string    `json:"answer_text"`
	Revision int       `json:"answer_revision"`
	Board    *boardRef `json:"board,omitempty"`
}
```

### solvePage

```go
type solvePage struct {
	ID        int64       `json:"id"`
	Title     string      `json:"title"`
	Status    string      `json:"status"`
	CanAnswer bool        `json:"can_answer"`
	IsTeacher bool        `json:"is_teacher"`
	Tasks     []solveTask `json:"tasks"`
}
```

## internal/boardhttp/materials.go

[Исходник](../../../backend/internal/boardhttp/materials.go) · Разбор: [[Backend 05 — Банк и материалы]].

### materialLink

```go
type materialLink struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Inline bool   `json:"inline"`
}
```

### TaskPresentation

```go
type TaskPresentation struct {
	HTML      string         `json:"condition_html,omitempty"`
	Materials []materialLink `json:"materials,omitempty"`
}
```

## internal/boardhttp/socket.go

[Исходник](../../../backend/internal/boardhttp/socket.go) · Разбор: [[Backend 08 — Доска и синхронизация]].

### boardChange

```go
type boardChange struct {
	seq      int64
	elements []json.RawMessage
}
```

### rooms

```go
type rooms struct {
	mu    sync.Mutex
	count int
	peers map[int64]map[chan boardChange]int64
}
```

### frame

```go
type frame struct {
	db.BoardSnapshot
	Type       string   `json:"type"`
	DraftOwner int64    `json:"draft_owner"`
	Ack        string   `json:"ack_op_id,omitempty"`
	Error      string   `json:"error,omitempty"`
	Conflicts  []string `json:"conflicts,omitempty"`
}
```

### boardConnection

```go
type boardConnection struct {
	handler *Handler
	socket  *websocket.Conn
	request *http.Request
	actor   int64
	id      int64
	lastSeq int64
	canEdit bool
}
```

### wireOperation

```go
type wireOperation struct {
	db.BoardOperation
	BaseSeq *int64 `json:"base_seq"`
}
```

## internal/db/account_security.go

[Исходник](../../../backend/internal/db/account_security.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]].

### AccountSettings

```go
type AccountSettings struct {
	Username          string `json:"username"`
	TelegramLinked    bool   `json:"telegram_linked"`
	TelegramUsername  string `json:"telegram_username"`
	TelegramReminders bool   `json:"telegram_reminders"`
}
```

### TelegramProof

```go
type TelegramProof struct {
	ID        int64
	Username  string
	Hash      []byte
	ExpiresAt time.Time
}
```

### PasswordResetRequest

```go
type PasswordResetRequest struct {
	UserID      int64
	Email       string
	AuthVersion int64
	RequestedAt time.Time
}
```

## internal/db/boards.go

[Исходник](../../../backend/internal/db/boards.go) · Разбор: [[Backend 08 — Доска и синхронизация]].

### BoardMeta

```go
type BoardMeta struct {
	Seq     int64 `json:"seq"`
	CanEdit bool  `json:"can_edit"`
}
```

### BoardSnapshot

```go
type BoardSnapshot struct {
	Seq      int64             `json:"seq"`
	Elements []json.RawMessage `json:"elements"`
	CanEdit  bool              `json:"can_edit"`
}
```

### BoardOperation

```go
type BoardOperation struct {
	ID      string       `json:"op_id"`
	BaseSeq int64        `json:"base_seq"`
	Payload BoardPayload `json:"payload"`
}
```

### BoardOperationResult

```go
type BoardOperationResult struct {
	BoardSnapshot
	Delta     []json.RawMessage
	Conflicts []string
	Duplicate bool
}
```

### BoardPayload

```go
type BoardPayload struct {
	Elements []json.RawMessage `json:"elements"`
}
```

### SolveAttempt

```go
type SolveAttempt struct {
	ID        int64
	Title     string
	Status    string
	CanAnswer bool
	IsTeacher bool
	Tasks     []SolveTask
}
```

### SolveTask

```go
type SolveTask struct {
	ItemID, BoardID int64
	VersionID       int64
	Position        int
	Part            *int16
	Prompt, Answer  string
	Revision        int
}
```

### boardElement

```go
type boardElement struct {
	ID      string
	Type    string
	FileID  string
	Deleted bool
	JSON    json.RawMessage
	fields  map[string]json.RawMessage
}
```

## internal/db/dashboard.go

[Исходник](../../../backend/internal/db/dashboard.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### DashboardDay

```go
type DashboardDay struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}
```

### TeacherDashboard

```go
type TeacherDashboard struct {
	Pending  int            `json:"pending"`
	Activity []DashboardDay `json:"activity"`
}
```

## internal/db/db.go

[Исходник](../../../backend/internal/db/db.go) · Разбор: [[Backend 01 — Запуск и HTTP]].

### DB

```go
type DB struct {
	Pool *pgxpool.Pool
}
```

## internal/db/group_models.go

[Исходник](../../../backend/internal/db/group_models.go) · Разбор: [[Backend 04 — Ученики и группы]].

### Group

```go
type Group struct {
	ID        int64
	TeacherID int64
	Name      string
	Subject   *string
	Status    string
	CreatedAt time.Time
}
```

### NewGroup

```go
type NewGroup struct {
	TeacherID int64
	Name      string
	Subject   *string
}
```

### NewInvitation

```go
type NewInvitation struct {
	TeacherID    int64
	GroupID      *int64
	InviteeEmail *string
	TokenHash    string
	ExpiresAt    time.Time
}
```

### Invitation

```go
type Invitation struct {
	ID           int64
	TeacherID    int64
	GroupID      *int64
	InviteeEmail *string
	Status       string
	ExpiresAt    time.Time
	AcceptedBy   *int64
	AcceptedAt   *time.Time
	CreatedAt    time.Time
}
```

## internal/db/homework.go

[Исходник](../../../backend/internal/db/homework.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### HomeworkProgress

```go
type HomeworkProgress struct {
	Saved int `json:"saved"`
	Total int `json:"total"`
}
```

### HomeworkRow

```go
type HomeworkRow struct {
	ID            int64             `json:"id"`
	WorksheetID   int64             `json:"worksheet_id"`
	StudentID     int64             `json:"student_id"`
	Title         string            `json:"worksheet_title"`
	StudentName   string            `json:"student_name"`
	Subject       string            `json:"subject"`
	Distribution  string            `json:"distribution_id"`
	DueAt         *time.Time        `json:"due_at"`
	Status        string            `json:"status"`
	AttemptStatus string            `json:"attempt_status,omitempty"`
	AttemptID     int64             `json:"attempt_id,omitempty"`
	SubmittedAt   *time.Time        `json:"submitted_at,omitempty"`
	CanRemind     bool              `json:"can_remind"`
	Progress      *HomeworkProgress `json:"progress"`
}
```

### HomeworkFilter

```go
type HomeworkFilter struct {
	StudentID    int64
	BeforeID     int64
	Limit        int
	Tab          string
	Distribution string
}
```

### HomeworkPage

```go
type HomeworkPage struct {
	Total        int           `json:"total"`
	NextBeforeID *int64        `json:"next_before_id"`
	Rows         []HomeworkRow `json:"rows"`
}
```

## internal/db/learning_models.go

[Исходник](../../../backend/internal/db/learning_models.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]].

### Assignment

```go
type Assignment struct {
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
```

### Attempt

```go
type Attempt struct {
	IsLate            bool
	ID                int64
	AssignmentID      int64
	WorksheetID       int64
	AttemptNo         int
	Status            string
	StartedAt         time.Time
	SubmittedAt       *time.Time
	ResultPublishedAt *time.Time
}
```

### AnswerInput

```go
type AnswerInput struct {
	WorksheetItemID  int64
	Text             string
	Data             map[string]any
	ExpectedRevision int
}
```

### SavedAnswer

```go
type SavedAnswer struct {
	WorksheetItemID int64 `json:"worksheet_item_id"`
	AnswerRevision  int   `json:"answer_revision"`
}
```

### AnswerGrade

```go
type AnswerGrade struct {
	IsCorrect bool   `json:"is_correct"`
	Score     string `json:"score"`
	Comment   string `json:"comment"`
}
```

### StudentAnswer

```go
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
```

### TeacherAnswer

```go
type TeacherAnswer struct {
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

	LiveState *int
}
```

## internal/db/lessons.go

[Исходник](../../../backend/internal/db/lessons.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### Lesson

```go
type Lesson struct {
	ID            int64     `json:"id"`
	Title         string    `json:"title"`
	StartAt       time.Time `json:"start_at"`
	EndAt         time.Time `json:"end_at"`
	StudentID     *int64    `json:"student_id,omitempty"`
	GroupID       *int64    `json:"group_id,omitempty"`
	RecipientName string    `json:"recipient_name,omitempty"`
	Revision      int64     `json:"revision,omitempty"`
	TeacherName   string    `json:"teacher_name,omitempty"`
}
```

### LessonInput

```go
type LessonInput struct {
	Title            string    `json:"title"`
	StartAt          time.Time `json:"start_at"`
	EndAt            time.Time `json:"end_at"`
	StudentID        *int64    `json:"student_id"`
	GroupID          *int64    `json:"group_id"`
	ExpectedRevision *int64    `json:"expected_revision"`
}
```

## internal/db/models.go

[Исходник](../../../backend/internal/db/models.go) · Разбор: [[Backend 05 — Банк и материалы]].

### Task

```go
type Task struct {
	SourceURL   string
	SourceSite  string
	Subject     string
	TaskNumber  int
	ContentText string
	Answer      string

	Year     int
	ExamType string
	TaskType string
	Solution string

	Metadata map[string]any

	ID               int64
	ContentHash      string
	CurrentVersionID int64
	VersionNumber    int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
```

### TaskArtifact

```go
type TaskArtifact struct {
	ID               int64
	TaskVersionID    int64
	Type             string
	ArtifactKey      string
	FilePath         string
	ExternalURL      string
	OriginalFilename string
	MimeType         string
	FileSize         int64
	Checksum         string
	StorageType      string
	Status           string
	ErrorMessage     string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
```

### AddTaskResult

```go
type AddTaskResult struct {
	TaskID     int64
	VersionID  int64
	VersionNum int
	WasCreated bool
}
```

### TaskFilter

```go
type TaskFilter struct {
	Subject    string
	Year       int
	TaskNumber int
	TaskType   string
	ExamType   string
	Difficulty string
	Sort       string

	Limit int
}
```

## internal/db/result_summary.go

[Исходник](../../../backend/internal/db/result_summary.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### ResultSummaryOptions

```go
type ResultSummaryOptions struct {
	From      *time.Time
	To        *time.Time
	StudentID *int64
	Before    *time.Time
	BeforeID  int64
	Limit     int
}
```

### ResultMetrics

```go
type ResultMetrics struct {
	Count   int64  `json:"count"`
	Score   string `json:"score"`
	Maximum string `json:"maximum"`
	Percent *int   `json:"percent"`
}
```

### StudentResultMetrics

```go
type StudentResultMetrics struct {
	StudentID   int64  `json:"student_id"`
	StudentName string `json:"student_name"`
	ResultMetrics
}
```

### TaskNumberResultMetrics

```go
type TaskNumberResultMetrics struct {
	Subject    string `json:"subject"`
	ExamType   string `json:"exam_type"`
	TaskNumber *int   `json:"task_number"`
	ResultMetrics
}
```

### ResultHistoryEntry

```go
type ResultHistoryEntry struct {
	ID          int64     `json:"id"`
	StudentID   int64     `json:"student_id"`
	StudentName string    `json:"student_name"`
	Title       string    `json:"title"`
	AttemptNo   int       `json:"attempt_no"`
	SubmittedAt time.Time `json:"submitted_at"`
	Score       string    `json:"score"`
	Maximum     string    `json:"maximum"`
	Percent     *int      `json:"percent"`
}
```

### ResultSummary

```go
type ResultSummary struct {
	Summary       ResultMetrics             `json:"summary"`
	ByStudent     []StudentResultMetrics    `json:"by_student"`
	ByTaskNumber  []TaskNumberResultMetrics `json:"by_task_number"`
	History       []ResultHistoryEntry      `json:"history"`
	Recent        []ResultHistoryEntry      `json:"recent"`
	NextCursor    string                    `json:"next_cursor"`
	Daily         []ResultDay               `json:"daily"`
	Weekly        []ResultWeek              `json:"weekly"`
	Correct       int                       `json:"correct"`
	Timed         int                       `json:"timed"`
	OnTime        int                       `json:"on_time"`
	TimingUnknown int                       `json:"timing_unknown"`
}
```

### ResultDay

```go
type ResultDay struct {
	Day     string `json:"day"`
	Subject string `json:"subject"`
	Percent int    `json:"percent"`
}
```

### ResultWeek

```go
type ResultWeek struct {
	Week   string `json:"week"`
	OnTime int    `json:"on_time"`
	Late   int    `json:"late"`
}
```

## internal/db/task_blocks.go

[Исходник](../../../backend/internal/db/task_blocks.go) · Разбор: [[Backend 05 — Банк и материалы]].

### RelatedTask

```go
type RelatedTask struct {
	ID         int64 `json:"id"`
	TaskNumber int   `json:"task_number"`
}
```

### RelatedTaskBlock

```go
type RelatedTaskBlock struct {
	CommonText string        `json:"common_text"`
	Tasks      []RelatedTask `json:"tasks"`
}
```

### taskBlockKey

```go
type taskBlockKey struct {
	site, subject, exam, id string
}
```

## internal/db/task_catalog.go

[Исходник](../../../backend/internal/db/task_catalog.go) · Разбор: [[Backend 05 — Банк и материалы]].

### TaskCatalogPage

```go
type TaskCatalogPage struct {
	Tasks        []*Task
	NextBeforeID *int64
}
```

## internal/db/task_conditions.go

[Исходник](../../../backend/internal/db/task_conditions.go) · Разбор: [[Backend 05 — Банк и материалы]].

### ConditionArtifact

```go
type ConditionArtifact struct {
	ID                          int64
	Kind, Key, Name, Path, MIME string
}
```

### TaskCondition

```go
type TaskCondition struct {
	HTML      string
	Artifacts []ConditionArtifact
}
```

## internal/db/task_pick.go

[Исходник](../../../backend/internal/db/task_pick.go) · Разбор: [[Backend 05 — Банк и материалы]].

### TaskRequirement

```go
type TaskRequirement struct {
	TaskNumber int    `json:"task_number"`
	Difficulty string `json:"difficulty"`
	Count      int    `json:"count"`
}
```

### TaskPickRequest

```go
type TaskPickRequest struct {
	Subject        string            `json:"subject"`
	ExamType       string            `json:"exam_type"`
	Requirements   []TaskRequirement `json:"requirements"`
	ExcludeTaskIDs []int64           `json:"exclude_task_ids"`
}
```

### TaskPickGroup

```go
type TaskPickGroup struct {
	TaskRequirement
	Tasks   []*Task
	Missing int
}
```

## internal/db/teacher_overview.go

[Исходник](../../../backend/internal/db/teacher_overview.go) · Разбор: [[Backend 04 — Ученики и группы]].

### TeacherStudentsPage

```go
type TeacherStudentsPage struct {
	Students []TeacherStudentView
	Total    int
}
```

### TeacherGroupsPage

```go
type TeacherGroupsPage struct {
	Groups        []TeacherGroupView
	Total         int
	ActiveCount   int
	ArchivedCount int
}
```

## internal/db/teacher_people.go

[Исходник](../../../backend/internal/db/teacher_people.go) · Разбор: [[Backend 04 — Ученики и группы]].

### StudentCardSettings

```go
type StudentCardSettings struct {
	Phone       string `json:"phone"`
	Telegram    string `json:"telegram"`
	Program     string `json:"program"`
	Note        string `json:"note"`
	AvatarColor string `json:"avatar_color"`
}
```

### StudentCardPatch

```go
type StudentCardPatch struct {
	Phone       *string `json:"phone"`
	Telegram    *string `json:"telegram"`
	Program     *string `json:"program"`
	Note        *string `json:"note"`
	AvatarColor *string `json:"avatar_color"`
}
```

### StudentBoardCard

```go
type StudentBoardCard struct {
	ID        int64           `json:"id"`
	AttemptID int64           `json:"attempt_id"`
	Title     string          `json:"title"`
	Position  *int            `json:"position"`
	UpdatedAt time.Time       `json:"updated_at"`
	Preview   json.RawMessage `json:"preview"`
}
```

### GroupWorkRow

```go
type GroupWorkRow struct {
	ID           int64         `json:"id"`
	WorksheetID  int64         `json:"worksheet_id"`
	Title        string        `json:"worksheet_title"`
	Subject      string        `json:"subject"`
	Distribution string        `json:"distribution_id"`
	Recipients   []HomeworkRow `json:"recipients"`
}
```

### GroupWorkPage

```go
type GroupWorkPage struct {
	Total int            `json:"total"`
	Rows  []GroupWorkRow `json:"rows"`
}
```

## internal/db/teacher_views.go

[Исходник](../../../backend/internal/db/teacher_views.go) · Разбор: [[Backend 04 — Ученики и группы]].

### StudentGroupView

```go
type StudentGroupView struct {
	ID   int64
	Name string
}
```

### TeacherStudentView

```go
type TeacherStudentView struct {
	ID          int64
	Name        string
	Email       string
	Username    string
	Phone       string
	Telegram    string
	AvatarColor string
	Grade       *int16
	Status      string
	Groups      []StudentGroupView
}
```

### TeacherGroupMemberView

```go
type TeacherGroupMemberView struct {
	ID    int64
	Name  string
	Email string
	Grade *int16
}
```

### TeacherGroupView

```go
type TeacherGroupView struct {
	ID      int64
	Name    string
	Subject *string
	Exam    string
	Status  string
	Members []TeacherGroupMemberView
}
```

## internal/db/user_models.go

[Исходник](../../../backend/internal/db/user_models.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]].

### User

```go
type User struct {
	ID          int64
	Email       string
	Name        string
	Role        string
	Grade       *int16
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	AuthVersion int64
}
```

### NewUser

```go
type NewUser struct {
	Email        string
	Username     string
	PasswordHash string
	Name         string
	Role         string
	Grade        *int16
}
```

### UserCredentials

```go
type UserCredentials struct {
	ID           int64
	Email        string
	PasswordHash string
	Role         string
	Status       string
	AuthVersion  int64
}
```

## internal/db/worksheet_drafts.go

[Исходник](../../../backend/internal/db/worksheet_drafts.go) · Разбор: [[Backend 06 — Варианты и конструктор]].

### DraftItem

```go
type DraftItem struct {
	TaskVersionID int64          `json:"task_version_id"`
	MaxScore      string         `json:"max_score"`
	Settings      map[string]any `json:"settings"`
}
```

### DraftTask

```go
type DraftTask struct {
	DraftItem
	ID          int64  `json:"id"`
	Subject     string `json:"subject"`
	TaskNumber  int    `json:"task_number"`
	TaskType    string `json:"task_type"`
	ContentText string `json:"content_text"`
	ExamType    string `json:"exam_type"`
	Difficulty  string `json:"difficulty"`
}
```

### SaveDraftInput

```go
type SaveDraftInput struct {
	Title            string      `json:"title"`
	Subject          string      `json:"subject"`
	MaxAttempts      int         `json:"max_attempts"`
	ExpectedRevision *int64      `json:"expected_revision"`
	Items            []DraftItem `json:"items"`
	Publish          bool        `json:"publish"`
}
```

## internal/db/worksheets.go

[Исходник](../../../backend/internal/db/worksheets.go) · Разбор: [[Backend 06 — Варианты и конструктор]].

### Worksheet

```go
type Worksheet struct {
	Revision    int64
	ID          int64
	TeacherID   int64
	Title       string
	Subject     string
	MaxAttempts int
	Status      string
	CreatedAt   time.Time
	PublishedAt *time.Time
	UpdatedAt   time.Time
	Difficulty  *string
	TaskCount   *int
}
```

### WorksheetItem

```go
type WorksheetItem struct {
	ID            int64
	WorksheetID   int64
	TaskVersionID int64
	Position      int

	MaxScore string
	Settings map[string]any
}
```

## internal/db/workspace.go

[Исходник](../../../backend/internal/db/workspace.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### WorkspaceContent

```go
type WorkspaceContent struct {
	Text *string    `json:"text,omitempty"`
	Rows [][]string `json:"rows,omitempty"`
}
```

### WorkspaceInput

```go
type WorkspaceInput struct {
	Kind             string           `json:"kind"`
	Title            string           `json:"title"`
	Content          WorkspaceContent `json:"content"`
	ExpectedRevision *int64           `json:"expected_revision,omitempty"`
}
```

### WorkspaceFile

```go
type WorkspaceFile struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Size int    `json:"size"`
}
```

### WorkspaceItem

```go
type WorkspaceItem struct {
	ID        int64             `json:"id"`
	Kind      string            `json:"kind"`
	Title     string            `json:"title"`
	Revision  int64             `json:"revision"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Content   *WorkspaceContent `json:"content,omitempty"`
	File      *WorkspaceFile    `json:"file,omitempty"`
}
```

## internal/learningdata/dto.go

[Исходник](../../../backend/internal/learningdata/dto.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]].

### AssignmentDTO

```go
type AssignmentDTO struct {
	CanRemind      bool                 `json:"can_remind"`
	ID             int64                `json:"id"`
	WorksheetID    int64                `json:"worksheet_id"`
	WorksheetTitle string               `json:"worksheet_title,omitempty"`
	StudentID      int64                `json:"student_id"`
	AssignedBy     int64                `json:"assigned_by"`
	GroupID        *int64               `json:"group_id"`
	DistributionID string               `json:"distribution_id"`
	DueAt          *time.Time           `json:"due_at"`
	Status         string               `json:"status"`
	AssignedAt     time.Time            `json:"assigned_at"`
	MaxAttempts    int                  `json:"max_attempts"`
	FeedbackMode   string               `json:"feedback_mode"`
	Subject        string               `json:"subject,omitempty"`
	StudentName    string               `json:"student_name,omitempty"`
	AttemptID      *int64               `json:"attempt_id,omitempty"`
	AttemptStatus  *string              `json:"attempt_status,omitempty"`
	Progress       *db.HomeworkProgress `json:"progress,omitempty"`
}
```

### AttemptDTO

```go
type AttemptDTO struct {
	ID                int64      `json:"id"`
	AssignmentID      int64      `json:"assignment_id"`
	WorksheetID       int64      `json:"worksheet_id"`
	AttemptNo         int        `json:"attempt_no"`
	Status            string     `json:"status"`
	StartedAt         time.Time  `json:"started_at"`
	SubmittedAt       *time.Time `json:"submitted_at"`
	ResultPublishedAt *time.Time `json:"result_published_at"`
	IsLate            bool       `json:"is_late"`
}
```

### TeacherAnswerDTO

```go
type TeacherAnswerDTO struct {
	WorksheetItemID int64          `json:"worksheet_item_id"`
	TaskVersionID   int64          `json:"-"`
	Content         string         `json:"content,omitempty"`
	MaxScore        string         `json:"max_score,omitempty"`
	Position        int            `json:"position"`
	Text            string         `json:"text"`
	Data            map[string]any `json:"data"`
	AnswerRevision  int            `json:"answer_revision"`
	GradeStatus     string         `json:"grade_status"`
	GradedRevision  *int           `json:"graded_revision"`
	IsCorrect       *bool          `json:"is_correct"`
	Score           *string        `json:"score"`
	Comment         string         `json:"comment"`
	ExpectedAnswer  string         `json:"expected_answer,omitempty"`
	CanAutoGrade    bool           `json:"can_auto_grade"`
	LiveState       *int           `json:"live_state"`
}
```

### AssignWorksheetRequest

```go
type AssignWorksheetRequest struct {
	WorksheetID  int64      `json:"worksheet_id"`
	StudentID    int64      `json:"student_id"`
	Distribution string     `json:"distribution"`
	DueAt        *time.Time `json:"due_at"`
	FeedbackMode string     `json:"feedback_mode,omitempty"`
}
```

### AssignWorksheetToGroupRequest

```go
type AssignWorksheetToGroupRequest struct {
	WorksheetID  int64      `json:"worksheet_id"`
	GroupID      int64      `json:"group_id"`
	Distribution string     `json:"distribution"`
	DueAt        *time.Time `json:"due_at"`
	FeedbackMode string     `json:"feedback_mode,omitempty"`
}
```

### UpdateStatusRequest

```go
type UpdateStatusRequest struct {
	Status string `json:"status"`
}
```

### UpdateDeadlineRequest

```go
type UpdateDeadlineRequest struct {
	DueAt *time.Time `json:"due_at"`
}
```

### SaveAnswerRequest

```go
type SaveAnswerRequest struct {
	Text             string         `json:"text"`
	Data             map[string]any `json:"data"`
	ExpectedRevision int            `json:"expected_revision"`
}
```

### ReviewAnswerRequest

```go
type ReviewAnswerRequest struct {
	Revision int    `json:"revision"`
	Score    string `json:"score"`
	Comment  string `json:"comment"`
}
```

### AutoGradeRequest

```go
type AutoGradeRequest struct {
	Revision int `json:"revision"`
}
```

## internal/learningdata/service.go

[Исходник](../../../backend/internal/learningdata/service.go) · Разбор: [[Backend 07 — Домашняя работа и проверка]].

### Service

```go
type Service struct {
	Store *db.DB
}
```

## internal/teacherdata/dto.go

[Исходник](../../../backend/internal/teacherdata/dto.go) · Разбор: [[Backend 04 — Ученики и группы]].

### ProfileDTO

```go
type ProfileDTO struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	Status string `json:"status"`
}
```

### StudentGroupDTO

```go
type StudentGroupDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
```

### StudentListItemDTO

```go
type StudentListItemDTO struct {
	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Email       string            `json:"email"`
	Username    string            `json:"username"`
	Phone       string            `json:"phone"`
	Telegram    string            `json:"telegram"`
	AvatarColor string            `json:"avatar_color"`
	Grade       *int16            `json:"grade"`
	State       string            `json:"state"`
	Initials    string            `json:"initials"`
	Groups      []StudentGroupDTO `json:"groups"`
}
```

### StudentListResponse

```go
type StudentListResponse struct {
	Students    []StudentListItemDTO `json:"students"`
	Total       int                  `json:"total"`
	ActiveCount int                  `json:"active_count"`
}
```

### GroupMemberDTO

```go
type GroupMemberDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Initials string `json:"initials"`
	Grade    *int16 `json:"grade"`
}
```

### GroupListItemDTO

```go
type GroupListItemDTO struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Subject     *string          `json:"subject"`
	Exam        string           `json:"exam"`
	State       string           `json:"state"`
	MemberCount int              `json:"member_count"`
	Members     []GroupMemberDTO `json:"members"`
}
```

### GroupListResponse

```go
type GroupListResponse struct {
	Groups        []GroupListItemDTO `json:"groups"`
	Total         int                `json:"total"`
	ActiveCount   int                `json:"active_count"`
	ArchivedCount int                `json:"archived_count"`
}
```

## internal/teacherdata/service.go

[Исходник](../../../backend/internal/teacherdata/service.go) · Разбор: [[Backend 04 — Ученики и группы]].

### Service

```go
type Service struct {
	Store *db.DB
}
```

## internal/worksheetdata/dto.go

[Исходник](../../../backend/internal/worksheetdata/dto.go) · Разбор: [[Backend 06 — Варианты и конструктор]].

### WorksheetDTO

```go
type WorksheetDTO struct {
	Difficulty  *string    `json:"difficulty"`
	Revision    int64      `json:"revision"`
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Subject     string     `json:"subject"`
	MaxAttempts int        `json:"max_attempts"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	PublishedAt *time.Time `json:"published_at"`
	TaskCount   *int       `json:"task_count,omitempty"`
}
```

### WorksheetItemDTO

```go
type WorksheetItemDTO struct {
	ID            int64          `json:"id"`
	TaskVersionID int64          `json:"task_version_id"`
	Position      int            `json:"position"`
	MaxScore      string         `json:"max_score"`
	Settings      map[string]any `json:"settings"`
}
```

### WorksheetDetailDTO

```go
type WorksheetDetailDTO struct {
	WorksheetDTO
	Items []WorksheetItemDTO `json:"items"`
}
```

### WorksheetListResponse

```go
type WorksheetListResponse struct {
	Worksheets []WorksheetDTO `json:"worksheets"`
	Total      int            `json:"total"`
}
```

### CreateWorksheetRequest

```go
type CreateWorksheetRequest struct {
	Title       string `json:"title"`
	Subject     string `json:"subject"`
	MaxAttempts int    `json:"max_attempts"`
}
```

### UpdateWorksheetRequest

```go
type UpdateWorksheetRequest struct {
	Title       string `json:"title"`
	Subject     string `json:"subject"`
	MaxAttempts int    `json:"max_attempts"`
}
```

### AddWorksheetItemRequest

```go
type AddWorksheetItemRequest struct {
	TaskVersionID int64          `json:"task_version_id"`
	Position      int            `json:"position"`
	MaxScore      string         `json:"max_score"`
	Settings      map[string]any `json:"settings"`
}
```

### UpdateWorksheetItemRequest

```go
type UpdateWorksheetItemRequest struct {
	MaxScore string         `json:"max_score"`
	Settings map[string]any `json:"settings"`
}
```

### ReorderWorksheetItemsRequest

```go
type ReorderWorksheetItemsRequest struct {
	ItemIDs []int64 `json:"item_ids"`
}
```

### CloneWorksheetRequest

```go
type CloneWorksheetRequest struct {
	Title string `json:"title"`
}
```

## internal/worksheetdata/service.go

[Исходник](../../../backend/internal/worksheetdata/service.go) · Разбор: [[Backend 06 — Варианты и конструктор]].

### Service

```go
type Service struct {
	Store *db.DB
}
```
