---
tags: [backend, implementation, obsidian]
snapshot_date: 2026-12-08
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
	store                   *db.DB
	sessions                *sessions
	telegram                *telegramClient
	mail                    *resetMailer
	mailSlots               chan struct{}
	telegramConnections     telegramConnections
	lessonNotificationSlots chan struct{}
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

## cmd/server/crm.go

[Исходник](../../../backend/cmd/server/crm.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### crmHandler

```go
type crmHandler struct {
	store    crm.Store
	sessions *sessions
}
```

## cmd/server/google_calendar.go

[Исходник](../../../backend/cmd/server/google_calendar.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### googleLesson

```go
type googleLesson struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Start      time.Time `json:"start_at"`
	End        time.Time `json:"end_at"`
	SyncStatus string    `json:"sync_status"`
}
```

### googleCalendarView

```go
type googleCalendarView struct {
	Enabled           bool                  `json:"enabled"`
	Connected         bool                  `json:"connected"`
	Lessons           []googleLesson        `json:"lessons"`
	Windows           []db.CalendarInterval `json:"windows"`
	AvailabilityError bool                  `json:"availability_error"`
}
```

## cmd/server/google_calendar_client.go

[Исходник](../../../backend/cmd/server/google_calendar_client.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### googleCalendar

```go
type googleCalendar struct {
	store                               *db.DB
	sessions                            *sessions
	client                              *http.Client
	clientID, clientSecret, redirectURL string
	consentURL, tokenURL, apiURL        string
	secrets                             cipher.AEAD
	eventKey                            []byte
}
```

### googleToken

```go
type googleToken struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
}
```

### googleEventTime

```go
type googleEventTime struct {
	DateTime string `json:"dateTime,omitempty"`
	Date     string `json:"date,omitempty"`
}
```

### googleEvent

```go
type googleEvent struct {
	ID           string          `json:"id,omitempty"`
	Summary      string          `json:"summary,omitempty"`
	Status       string          `json:"status,omitempty"`
	Transparency string          `json:"transparency,omitempty"`
	Start        googleEventTime `json:"start"`
	End          googleEventTime `json:"end"`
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

## cmd/server/telegram_connect.go

[Исходник](../../../backend/cmd/server/telegram_connect.go) · Разбор: [[Backend 11 — Telegram и почта]].

### telegramLink

```go
type telegramLink struct {
	userID, authVersion int64
	expires             time.Time
}
```

### telegramConnections

```go
type telegramConnections struct {
	mu      sync.Mutex
	pending map[string]telegramLink
}
```

### telegramUpdate

```go
type telegramUpdate struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string
		Chat struct {
			ID   int64
			Type string
		}
		From struct {
			ID       int64
			Username string
			IsBot    bool `json:"is_bot"`
		}
	}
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
	store              *db.DB
	actor              Actor
	origin             string
	dataRoot           string
	rooms              rooms
	renderPresentation presentationRenderer
	presentationSlot   chan struct{}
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
	LessonID  *int64      `json:"lesson_id,omitempty"`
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

## internal/boardhttp/presentation.go

[Исходник](../../../backend/internal/boardhttp/presentation.go) · Разбор: [[Backend 08 — Доска и синхронизация]].

### presentationRenderer

```go
type presentationRenderer func(context.Context, []byte, int) ([][]byte, error)
```

## internal/boardhttp/presentation_render.go

[Исходник](../../../backend/internal/boardhttp/presentation_render.go) · Разбор: [[Backend 08 — Доска и синхронизация]].

### pptxContents

```go
type pptxContents struct {
	slideCount          int
	hasPresentation     bool
	hasPresentationType bool
	hasRootRelationship bool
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

## internal/crm/entries.go

[Исходник](../../../backend/internal/crm/entries.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### EntriesPage

```go
type EntriesPage struct {
	Entries []Entry `json:"entries"`
	Next    string  `json:"next,omitempty"`
}
```

## internal/crm/models.go

[Исходник](../../../backend/internal/crm/models.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### Period

```go
type Period struct {
	From string `json:"from"`
	To   string `json:"to"`
}
```

### Settings

```go
type Settings struct {
	MonthlyGoalMinor   int64  `json:"monthly_goal_minor"`
	WeeklyGoalMinutes  int    `json:"weekly_goal_minutes"`
	ExpenseBudgetMinor *int64 `json:"expense_budget_minor"`
}
```

### Summary

```go
type Summary struct {
	Period
	Settings
	IncomeMinor           int64             `json:"income_minor"`
	ExpenseMinor          int64             `json:"expense_minor"`
	NetMinor              int64             `json:"net_minor"`
	ChargedMinor          int64             `json:"charged_minor"`
	HeldMinutes           int64             `json:"held_minutes"`
	PlannedMinutes        int64             `json:"planned_minutes"`
	HeldLessons           int64             `json:"held_lessons"`
	ActiveStudents        int64             `json:"active_students"`
	WeeklyMinutes         int64             `json:"weekly_minutes"`
	MonthlyPlanMinor      int64             `json:"monthly_plan_minor"`
	EffectiveRateMinor    *int64            `json:"effective_rate_minor"`
	DebtMinor             int64             `json:"debt_minor"`
	AdvanceMinor          int64             `json:"advance_minor"`
	Weeks                 []WeeklyTotals    `json:"weeks"`
	Months                []WeeklyTotals    `json:"months"`
	PlannedLessons        int64             `json:"planned_lessons"`
	CanceledLessons       int64             `json:"canceled_lessons"`
	PlannedMinor          int64             `json:"planned_minor"`
	PaymentCount          int64             `json:"payment_count"`
	AveragePaymentMinor   int64             `json:"average_payment_minor"`
	RecurringExpenseMinor int64             `json:"recurring_expense_minor"`
	OneTimeExpenseMinor   int64             `json:"one_time_expense_minor"`
	PausedStudents        int64             `json:"paused_students"`
	NewStudents           int64             `json:"new_students"`
	TotalStudents         int64             `json:"total_students"`
	StudentActivity       []StudentActivity `json:"student_activity"`
	ExpenseCategories     []ExpenseCategory `json:"expense_categories"`
}
```

### WeeklyTotals

```go
type WeeklyTotals struct {
	From         string           `json:"from"`
	To           string           `json:"to"`
	Income       int64            `json:"income"`
	Expense      int64            `json:"expense"`
	Held         int64            `json:"held"`
	Planned      int64            `json:"planned"`
	Charged      int64            `json:"charged"`
	PlannedMinor int64            `json:"planned_minor"`
	Categories   map[string]int64 `json:"categories"`
}
```

### StudentActivity

```go
type StudentActivity struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Subject        string `json:"subject"`
	Billing        string `json:"billing"`
	Paid           int64  `json:"paid"`
	Charged        int64  `json:"charged"`
	Held           int64  `json:"held"`
	Minutes        int64  `json:"minutes"`
	Balance        int64  `json:"balance"`
	AdvanceMinutes *int64 `json:"advance_minutes"`
	LastPaid       string `json:"last_paid"`
	PlannedMinor   int64  `json:"planned_minor"`
	NextPlanned    string `json:"next_planned"`
}
```

### ExpenseCategory

```go
type ExpenseCategory struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
	Count  int64  `json:"count"`
}
```

### StudentInput

```go
type StudentInput struct {
	PlatformStudentID *int64 `json:"platform_student_id"`
	Name              string `json:"name"`
	Subject           string `json:"subject"`
	Telegram          string `json:"telegram"`
	VK                string `json:"vk"`
	Phone             string `json:"phone"`
	ParentContact     string `json:"parent_contact"`
	Note              string `json:"note"`
	Status            string `json:"status"`
	Billing           string `json:"billing"`
	StartedOn         string `json:"started_on"`
	EndedOn           string `json:"ended_on"`
	RateMinor         int64  `json:"rate_minor"`
	WeeklyMinutes     int    `json:"weekly_minutes"`
	Revision          int    `json:"revision"`
}
```

### Student

```go
type Student struct {
	StudentInput
	ID           int64  `json:"id"`
	PaidMinor    int64  `json:"paid_minor"`
	ChargedMinor int64  `json:"charged_minor"`
	BalanceMinor int64  `json:"balance_minor"`
	LastPaidOn   string `json:"last_paid_on"`
	HeldMinutes  int64  `json:"held_minutes"`
	ProfileRate  bool   `json:"profile_rate"`
	ProfileHours bool   `json:"profile_hours"`
}
```

### EntryInput

```go
type EntryInput struct {
	RequestID       string `json:"request_id"`
	Kind            string `json:"kind"`
	StudentID       *int64 `json:"student_id"`
	OccurredOn      string `json:"occurred_on"`
	AmountMinor     *int64 `json:"amount_minor"`
	DurationMinutes *int   `json:"duration_minutes"`
	LessonStatus    string `json:"lesson_status"`
	Category        string `json:"category"`
	PaymentMethod   string `json:"payment_method"`
	ExpenseType     string `json:"expense_type,omitempty"`
	Purpose         string `json:"purpose,omitempty"`
	Note            string `json:"note"`
	Revision        int    `json:"revision"`
}
```

### Entry

```go
type Entry struct {
	ID              int64  `json:"id"`
	Kind            string `json:"kind"`
	StudentID       *int64 `json:"student_id"`
	StudentName     string `json:"student_name"`
	OccurredOn      string `json:"occurred_on"`
	AmountMinor     int64  `json:"amount_minor"`
	DurationMinutes *int   `json:"duration_minutes"`
	LessonStatus    string `json:"lesson_status"`
	LessonRateMinor *int64 `json:"lesson_rate_minor"`
	FixedCharge     bool   `json:"fixed_charge"`
	Category        string `json:"category"`
	PaymentMethod   string `json:"payment_method"`
	ExpenseType     string `json:"expense_type"`
	Purpose         string `json:"purpose"`
	Note            string `json:"note"`
	Revision        int    `json:"revision"`
	Voided          bool   `json:"voided"`
}
```

## internal/crm/store.go

[Исходник](../../../backend/internal/crm/store.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### Store

```go
type Store struct{ DB *db.DB }
```

## internal/crm/students.go

[Исходник](../../../backend/internal/crm/students.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### StudentsPage

```go
type StudentsPage struct {
	Students []Student `json:"students"`
	Next     int64     `json:"next,omitempty"`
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

## internal/db/admin.go

[Исходник](../../../backend/internal/db/admin.go) · Разбор: [[Backend 03 — Аккаунт и безопасность]].

### AdminUser

```go
type AdminUser struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
```

## internal/db/board_presentations.go

[Исходник](../../../backend/internal/db/board_presentations.go) · Разбор: [[Backend 08 — Доска и синхронизация]].

### BoardPresentationSlide

```go
type BoardPresentationSlide struct {
	Number  int    `json:"number"`
	BoardID int64  `json:"board_id"`
	Path    string `json:"ws_path"`
}
```

### BoardPresentation

```go
type BoardPresentation struct {
	Filename      string                   `json:"filename"`
	SelectedSlide int                      `json:"selected_slide"`
	Slides        []BoardPresentationSlide `json:"slides"`
}
```

### BoardPresentationState

```go
type BoardPresentationState struct {
	Presentation *BoardPresentation `json:"presentation"`
	CanEdit      bool               `json:"can_edit"`
	CanUpload    bool               `json:"can_upload"`
}
```

### boardDisplayQuery

```go
type boardDisplayQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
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
	LessonID  *int64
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

## internal/db/google_calendar.go

[Исходник](../../../backend/internal/db/google_calendar.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### CalendarInterval

```go
type CalendarInterval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}
```

### GoogleCalendarConnection

```go
type GoogleCalendarConnection struct {
	ID         string
	Credential []byte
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

## internal/db/import_runs.go

[Исходник](../../../backend/internal/db/import_runs.go) · Разбор: [[Backend 10 — Импорт заданий]].

### ImportIssue

```go
type ImportIssue struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}
```

### ImportReport

```go
type ImportReport struct {
	Added   int           `json:"added"`
	Updated int           `json:"updated"`
	Errors  int           `json:"errors"`
	Details []ImportIssue `json:"details"`
}
```

### AdminImportRun

```go
type AdminImportRun struct {
	ID         int64      `json:"id"`
	Source     string     `json:"source"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Status     string     `json:"status"`
	ImportReport
}
```

### AdminBankCounts

```go
type AdminBankCounts struct {
	Total    int64            `json:"total"`
	BySource map[string]int64 `json:"by_source"`
}
```

## internal/db/journal.go

[Исходник](../../../backend/internal/db/journal.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### JournalStudent

```go
type JournalStudent struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Program       string `json:"program"`
	WeeklyPlan    string `json:"weekly_plan"`
	WeeklyMinutes *int   `json:"weekly_minutes"`
	RateKopecks   *int64 `json:"rate_kopecks"`
	Revision      int64  `json:"revision"`
	HasCover      bool   `json:"has_cover"`
}
```

### JournalProfileInput

```go
type JournalProfileInput struct {
	WeeklyPlan       string `json:"weekly_plan"`
	WeeklyMinutes    *int   `json:"weekly_minutes"`
	RateKopecks      *int64 `json:"rate_kopecks"`
	ExpectedRevision int64  `json:"expected_revision"`
}
```

### JournalLessonInput

```go
type JournalLessonInput struct {
	Status           string `json:"status"`
	Payment          string `json:"payment"`
	HomeworkID       *int64 `json:"homework_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}
```

### JournalLessonRevision

```go
type JournalLessonRevision struct {
	ID       int64 `json:"id"`
	Revision int64 `json:"revision"`
}
```

### JournalLessonPatch

```go
type JournalLessonPatch struct {
	Status  string                  `json:"status"`
	Payment string                  `json:"payment"`
	Lessons []JournalLessonRevision `json:"lessons"`
}
```

### JournalMaterial

```go
type JournalMaterial struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Shared bool   `json:"shared"`
}
```

### JournalLesson

```go
type JournalLesson struct {
	ID             int64             `json:"id"`
	Title          string            `json:"title"`
	StartAt        time.Time         `json:"start_at"`
	EndAt          time.Time         `json:"end_at"`
	Individual     bool              `json:"individual"`
	TeacherName    string            `json:"teacher_name"`
	Status         string            `json:"status"`
	Payment        string            `json:"payment,omitempty"`
	Revision       int64             `json:"revision"`
	HomeworkID     *int64            `json:"homework_id"`
	HomeworkTitle  string            `json:"homework_title"`
	HomeworkStatus string            `json:"homework_status"`
	Materials      []JournalMaterial `json:"materials"`
}
```

### JournalHomeworkOption

```go
type JournalHomeworkOption struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}
```

### JournalView

```go
type JournalView struct {
	Student         *JournalStudent          `json:"student,omitempty"`
	Lessons         []JournalLesson          `json:"lessons"`
	HomeworkOptions *[]JournalHomeworkOption `json:"homework_options,omitempty"`
	NextCursor      *int64                   `json:"next_cursor,omitempty"`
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
	// -1: no answer, 0: incorrect, 1: correct, nil: pending.
	LiveState *int
}
```

## internal/db/lesson_room.go

[Исходник](../../../backend/internal/db/lesson_room.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### LessonActivity

```go
type LessonActivity struct {
	AssignmentID int64  `json:"assignment_id"`
	WorksheetID  int64  `json:"worksheet_id"`
	AttemptID    int64  `json:"attempt_id"`
	TaskID       *int64 `json:"task_id,omitempty"`
	Title        string `json:"title"`
	TaskCount    int    `json:"task_count"`
	StudentName  string `json:"student_name,omitempty"`
}
```

### LessonRoom

```go
type LessonRoom struct {
	ID          int64            `json:"id"`
	Title       string           `json:"title"`
	Participant string           `json:"participant"`
	Individual  bool             `json:"individual"`
	StartAt     time.Time        `json:"start_at"`
	EndAt       time.Time        `json:"end_at"`
	StartedAt   *time.Time       `json:"started_at"`
	Activities  []LessonActivity `json:"activities"`
}
```

### LessonActivityInput

```go
type LessonActivityInput struct {
	WorksheetID int64 `json:"worksheet_id"`
	TaskID      int64 `json:"task_id"`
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
	Individual    bool      `json:"individual"`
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
	// ЗАПОЛНЯЕТ ПАРСЕР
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

	// ЗАПОЛНЯЕТ БАЗА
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
	FilePath         string // "" если storage_type == "external"
	ExternalURL      string // "" если файл наш
	OriginalFilename string
	MimeType         string
	FileSize         int64
	Checksum         string // "sha256:..."
	StorageType      string // "local" | "s3" | "external"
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
	ExamType   string // Catalog filter.
	Difficulty string // Catalog filter.
	Subtype    string // OGE math catalog filter.
	Sort       string // Catalog order.

	Limit int // Кол-во возвращаемых задач
}
```

## internal/db/result_summary.go

[Исходник](../../../backend/internal/db/result_summary.go) · Разбор: [[Backend 09 — Статистика календарь workspace]].

### ResultSummaryOptions

```go
type ResultSummaryOptions struct {
	// From and To are inclusive calendar dates in Europe/Moscow.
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
	Correct    int    `json:"correct"`
	Partial    int    `json:"partial"`
	Incorrect  int    `json:"incorrect"`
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
	IsLate      bool      `json:"is_late"`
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
	Activity      []ResultActivityDay       `json:"activity"`
	Solved        int                       `json:"solved"`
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

### ResultActivityDay

```go
type ResultActivityDay struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}
```

## internal/db/task_blocks.go

[Исходник](../../../backend/internal/db/task_blocks.go) · Разбор: [[Backend 05 — Банк и материалы]].

### RelatedTask

```go
type RelatedTask struct {
	ID         int64  `json:"id"`
	TaskNumber int    `json:"task_number"`
	VersionID  int64  `json:"-"`
	Content    string `json:"-"`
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

### OGEMathSubtypeOption

```go
type OGEMathSubtypeOption struct {
	Name    string `json:"name"`
	Numbers []int  `json:"numbers"`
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
	Phone         string `json:"phone"`
	Telegram      string `json:"telegram"`
	Program       string `json:"program"`
	Note          string `json:"note"`
	AvatarColor   string `json:"avatar_color"`
	WeeklyMinutes *int   `json:"weekly_minutes,omitempty"`
	RateKopecks   *int64 `json:"rate_kopecks,omitempty"`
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
	Grade       *int16 // nil means NULL in PostgreSQL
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
	Revision        int64
	ID              int64
	TeacherID       int64
	Title           string
	Subject         string
	MaxAttempts     int
	Status          string
	CreatedAt       time.Time
	PublishedAt     *time.Time
	UpdatedAt       time.Time
	Difficulty      *string
	TaskCount       *int
	AssignmentCount int
}
```

### WorksheetItem

```go
type WorksheetItem struct {
	ID            int64
	WorksheetID   int64
	TaskVersionID int64
	Position      int
	// Decimal string avoids rounding scores, for example "2.50".
	MaxScore string
	Settings map[string]any
}
```

### WorksheetCounts

```go
type WorksheetCounts struct {
	All       int `json:"all"`
	Draft     int `json:"draft"`
	Published int `json:"published"`
	Archived  int `json:"archived"`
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
	GroupID        *int64               `json:"group_id"`        // null, если выдали лично
	DistributionID string               `json:"distribution_id"` // UUID операции выдачи
	DueAt          *time.Time           `json:"due_at"`          // дедлайн (может быть null)
	Status         string               `json:"status"`          // "active", "closed", "cancelled"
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
	Status            string     `json:"status"` // "draft", "submitted", "reviewed"
	StartedAt         time.Time  `json:"started_at"`
	SubmittedAt       *time.Time `json:"submitted_at"`        // null, если еще черновик
	ResultPublishedAt *time.Time `json:"result_published_at"` // когда опубликована оценка
	IsLate            bool       `json:"is_late"`             // сдано ли после дедлайна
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
	GradeStatus     string         `json:"grade_status"` // "pending", "auto", "manual"
	GradedRevision  *int           `json:"graded_revision"`
	IsCorrect       *bool          `json:"is_correct"` // null, если еще не проверено
	Score           *string        `json:"score"`      // null, если еще не проверено
	Comment         string         `json:"comment"`
	ExpectedAnswer  string         `json:"expected_answer,omitempty"`
	CanAutoGrade    bool           `json:"can_auto_grade"`
	LiveState       *int           `json:"live_state"` // -1 нет ответа, 0 неверно, 1 верно, null ждет проверки
}
```

### AssignWorksheetRequest

```go
type AssignWorksheetRequest struct {
	WorksheetID  int64      `json:"worksheet_id"`
	StudentID    int64      `json:"student_id"`
	Distribution string     `json:"distribution"` // UUID для идемпотентности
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
	ExpectedRevision int            `json:"expected_revision"` // для защиты от конфликтов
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
	Difficulty      *string    `json:"difficulty"`
	Revision        int64      `json:"revision"`
	ID              int64      `json:"id"`
	Title           string     `json:"title"`
	Subject         string     `json:"subject"`
	MaxAttempts     int        `json:"max_attempts"`
	Status          string     `json:"status"` //"draft", "published", "archive"
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	PublishedAt     *time.Time `json:"published_at"` // null, если вариант еще черновик
	TaskCount       *int       `json:"task_count,omitempty"`
	AssignmentCount int        `json:"assignment_count"`
}
```

### WorksheetItemDTO

```go
type WorksheetItemDTO struct {
	ID            int64          `json:"id"`
	TaskVersionID int64          `json:"task_version_id"`
	Position      int            `json:"position"`
	MaxScore      string         `json:"max_score"` // строка вида "2.50" для точности NUMERIC
	Settings      map[string]any `json:"settings"`  // Дополнительные настройки (например, подсказки или шкала перевода баллов)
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
	Worksheets []WorksheetDTO     `json:"worksheets"`
	Total      int                `json:"total"`
	Counts     db.WorksheetCounts `json:"counts"`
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
