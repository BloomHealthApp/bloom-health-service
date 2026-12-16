package request

import (
	"strings"
	"time"

	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
)

// Limits of POST /assistant/commands.
const (
	MaxAssistantTextChars = 500
	MaxAssistantHabits    = 50
	MaxAssistantHistory   = 6
	maxAssistantTitle     = 100
	maxAssistantID        = 64
)

// AssistantHabit is one of the owner's active habits as the app has it, including edits not yet synced.
type AssistantHabit struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	TrackingType     string   `json:"trackingType"`
	Target           float64  `json:"target"`
	TargetMax        *float64 `json:"targetMax"`
	TargetComparison string   `json:"targetComparison"`
	Unit             *string  `json:"unit"`
	Window           *struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"window"`
	TodayValue  *float64 `json:"todayValue"`
	TodayStatus string   `json:"todayStatus"`
}

// AssistantTurn is an earlier exchange of the same conversation, so a follow-up can be understood.
type AssistantTurn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// AssistantCommandReq is POST /assistant/commands.
type AssistantCommandReq struct {
	Text      string           `json:"text"`
	LocalDate string           `json:"localDate"`
	Habits    []AssistantHabit `json:"habits"`
	History   []AssistantTurn  `json:"history"`
}

var (
	assistantTracking = map[string]bool{"boolean": true, "quantity": true, "duration": true, "timeOfDay": true}
	assistantCompare  = map[string]bool{"atLeast": true, "atMost": true, "between": true, "by": true}
	assistantStatus   = map[string]bool{"": true, "complete": true, "incomplete": true, "skipped": true, "partial": true}
)

func within(s string, max int) bool { n := len([]rune(s)); return n >= 1 && n <= max }

// Validate trims the text and bounds every field, because all of it goes into the model prompt.
func (r *AssistantCommandReq) Validate() apperrors.IHttpError {
	r.Text = strings.TrimSpace(r.Text)
	if !within(r.Text, MaxAssistantTextChars) {
		return apperrors.BadRequestError("text must be 1-500 characters")
	}
	if _, err := time.Parse("2006-01-02", r.LocalDate); err != nil {
		return apperrors.BadRequestError("localDate must be YYYY-MM-DD")
	}
	if len(r.Habits) > MaxAssistantHabits {
		return apperrors.BadRequestError("at most 50 habits")
	}
	for _, h := range r.Habits {
		ok := within(h.ID, maxAssistantID) && within(h.Title, maxAssistantTitle) && assistantTracking[h.TrackingType] &&
			assistantCompare[h.TargetComparison] && assistantStatus[h.TodayStatus] && (h.Unit == nil || len([]rune(*h.Unit)) <= 20) &&
			(h.Window == nil || (len(h.Window.Start) == 5 && len(h.Window.End) == 5))
		if !ok {
			return apperrors.BadRequestError("invalid habit")
		}
	}
	if len(r.History) > MaxAssistantHistory {
		return apperrors.BadRequestError("at most 6 history turns")
	}
	for _, t := range r.History {
		if (t.Role != "user" && t.Role != "assistant") || !within(t.Text, MaxAssistantTextChars) {
			return apperrors.BadRequestError("invalid history turn")
		}
	}
	return nil
}
