package service

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/response"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
)

type schema = map[string]any

// modelTool is one entry of an OpenAI-compatible tool list.
type modelTool struct {
	Type     string        `json:"type"`
	Function modelFunction `json:"function"`
}

// modelFunction describes a callable tool; Parameters is a JSON schema.
type modelFunction struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  schema `json:"parameters"`
}

func tool(name, description string, props schema, required ...string) modelTool {
	if required == nil {
		required = []string{}
	}
	return modelTool{Type: "function", Function: modelFunction{Name: name, Description: description,
		Parameters: schema{"type": "object", "properties": props, "required": required, "additionalProperties": false}}}
}

func str(desc string) schema        { return schema{"type": "string", "description": desc} }
func num(desc string) schema        { return schema{"type": "number", "description": desc} }
func oneOf(values ...string) schema { return schema{"type": "string", "enum": values} }

var (
	workoutKinds  = []string{"strength", "cardio", "yoga", "walking", "badminton", "other"}
	reminderKeys  = []string{"wakeUp", "hydration", "workout", "eveningCheckIn", "bedtime"}
	screenNames   = []string{"progress", "calendar", "habit", "reminders"}
	trackingKinds = []string{"boolean", "quantity", "duration", "timeOfDay"}
)

// goalProps are shared by create_habit and edit_habit.
func goalProps() schema {
	return schema{
		"title":       str("habit name, up to 60 characters"),
		"target":      num("goal for quantity or duration (minutes) habits"),
		"targetTime":  str("goal for timeOfDay habits, 24h HH:mm"),
		"targetMax":   num("upper goal, only for a range"),
		"unit":        str("unit of a quantity habit, e.g. ml, pages"),
		"windowStart": str("start of the logging window, 24h HH:mm"),
		"windowEnd":   str("end of the logging window, 24h HH:mm"),
		"days":        schema{"type": "array", "items": schema{"type": "integer", "minimum": 0, "maximum": 6}, "description": "weekdays, 0 = Sunday; empty = every day"},
	}
}

func createProps() schema {
	p := goalProps()
	p["trackingType"] = oneOf(trackingKinds...)
	p["atMost"] = schema{"type": "boolean", "description": "true when the goal is a limit to stay under"}
	return p
}

func editProps() schema {
	p := goalProps()
	p["habitId"] = str("id from the list")
	p["clearWindow"] = schema{"type": "boolean"}
	return p
}

var assistantTools = []modelTool{
	tool("log_habit", "Set today's value of a habit (replaces it).", schema{"habitId": str("id from the list"),
		"value": num("yes/no: 1 done, 0 not done; quantity: amount; duration: minutes"), "time": str("timeOfDay habits only: when it happened, 24h HH:mm")}, "habitId"),
	tool("skip_habit", "Skip a habit for today.", schema{"habitId": str("id from the list")}, "habitId"),
	tool("add_water", "Add to today's water total.", schema{"ml": num("millilitres")}, "ml"),
	tool("add_steps", "Add to today's step total.", schema{"steps": num("steps")}, "steps"),
	tool("create_habit", "Add a new habit.", createProps(), "title", "trackingType"),
	tool("edit_habit", "Change a habit. Send only what changes.", editProps(), "habitId"),
	tool("archive_habit", "Remove a habit from the list; its history is kept.", schema{"habitId": str("id from the list")}, "habitId"),
	tool("log_workout", "Record a workout that was just finished.", schema{"type": oneOf(workoutKinds...), "minutes": num("length in minutes")}, "type", "minutes"),
	tool("set_reminder", "Change one of the app's daily reminders.", schema{"key": oneOf(reminderKeys...), "time": str("24h HH:mm"), "enabled": schema{"type": "boolean"}}, "key"),
	tool("open_screen", "Show a screen of the app.", schema{"screen": oneOf(screenNames...), "habitId": str("needed when screen is habit")}, "screen"),
}

// toolArgs is every argument any tool takes; pointers tell "not sent" from zero.
type toolArgs struct {
	HabitID      string   `json:"habitId"`
	Value        *float64 `json:"value"`
	Time         string   `json:"time"`
	Ml           *float64 `json:"ml"`
	Steps        *float64 `json:"steps"`
	Title        *string  `json:"title"`
	TrackingType string   `json:"trackingType"`
	Target       *float64 `json:"target"`
	TargetTime   string   `json:"targetTime"`
	TargetMax    *float64 `json:"targetMax"`
	Unit         *string  `json:"unit"`
	WindowStart  string   `json:"windowStart"`
	WindowEnd    string   `json:"windowEnd"`
	ClearWindow  bool     `json:"clearWindow"`
	Days         []int    `json:"days"`
	AtMost       bool     `json:"atMost"`
	Type         string   `json:"type"`
	Minutes      *float64 `json:"minutes"`
	Key          string   `json:"key"`
	Enabled      *bool    `json:"enabled"`
	Screen       string   `json:"screen"`
}

func minutesOfDay(hhmm string) (float64, bool) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil || len(hhmm) != 5 {
		return 0, false
	}
	return float64(t.Hour()*60 + t.Minute()), true
}

func between(v *float64, min, max float64) bool {
	return v != nil && !math.IsNaN(*v) && *v >= min && *v <= max
}

func isOneOf(s string, list []string) bool {
	for _, v := range list {
		if s == v {
			return true
		}
	}
	return false
}

// parseAssistantAction checks a model's tool call against the habits it was given. Anything it can't vouch
// for is refused, so the app only ever sees well-formed actions.
func parseAssistantAction(call dao.AssistantToolCall, habits []request.AssistantHabit) (response.AssistantAction, bool) {
	none := response.AssistantAction{}
	var a toolArgs
	if err := json.Unmarshal([]byte(call.Arguments), &a); err != nil {
		return none, false
	}
	var habit *request.AssistantHabit
	for i := range habits {
		if habits[i].ID == a.HabitID {
			habit = &habits[i]
		}
	}
	done := func(args map[string]any) (response.AssistantAction, bool) {
		return response.AssistantAction{Tool: call.Name, Args: args}, true
	}
	switch call.Name {
	case "log_habit":
		if habit == nil {
			return none, false
		}
		if habit.TrackingType == "timeOfDay" {
			m, ok := minutesOfDay(a.Time)
			if !ok {
				return none, false
			}
			return done(map[string]any{"habitId": habit.ID, "value": m})
		}
		if !between(a.Value, 0, 1_000_000) || (habit.TrackingType == "boolean" && *a.Value != 0 && *a.Value != 1) {
			return none, false
		}
		return done(map[string]any{"habitId": habit.ID, "value": *a.Value})
	case "skip_habit", "archive_habit":
		if habit == nil {
			return none, false
		}
		return done(map[string]any{"habitId": habit.ID})
	case "add_water":
		if !between(a.Ml, 1, 5000) {
			return none, false
		}
		return done(map[string]any{"ml": math.Round(*a.Ml)})
	case "add_steps":
		if !between(a.Steps, 1, 100_000) {
			return none, false
		}
		return done(map[string]any{"steps": math.Round(*a.Steps)})
	case "create_habit":
		if a.Title == nil || !isOneOf(a.TrackingType, trackingKinds) {
			return none, false
		}
		args, ok := goalArgs(a, a.TrackingType)
		if !ok {
			return none, false
		}
		if _, has := args["target"]; !has {
			if a.TrackingType != "boolean" {
				return none, false
			}
			args["target"] = 1.0
		}
		args["trackingType"], args["atMost"] = a.TrackingType, a.AtMost
		return done(args)
	case "edit_habit":
		if habit == nil {
			return none, false
		}
		args, ok := goalArgs(a, habit.TrackingType)
		if !ok {
			return none, false
		}
		if a.ClearWindow {
			args["window"] = nil
		}
		if len(args) == 0 {
			return none, false
		}
		args["habitId"] = habit.ID
		return done(args)
	case "log_workout":
		if !isOneOf(a.Type, workoutKinds) || !between(a.Minutes, 1, 600) {
			return none, false
		}
		return done(map[string]any{"type": a.Type, "minutes": math.Round(*a.Minutes)})
	case "set_reminder":
		if !isOneOf(a.Key, reminderKeys) {
			return none, false
		}
		args := map[string]any{"key": a.Key}
		if a.Time != "" {
			if _, ok := minutesOfDay(a.Time); !ok {
				return none, false
			}
			args["time"] = a.Time
		}
		if a.Enabled != nil {
			args["enabled"] = *a.Enabled
		}
		if len(args) == 1 {
			return none, false
		}
		return done(args)
	case "open_screen":
		if !isOneOf(a.Screen, screenNames) || (a.Screen == "habit" && habit == nil) {
			return none, false
		}
		args := map[string]any{"screen": a.Screen}
		if a.Screen == "habit" {
			args["habitId"] = habit.ID
		}
		return done(args)
	}
	return none, false
}

// goalArgs validates the fields create_habit and edit_habit share, for a habit of the given tracking type.
func goalArgs(a toolArgs, tracking string) (map[string]any, bool) {
	args := map[string]any{}
	if a.Title != nil {
		t := strings.TrimSpace(*a.Title)
		if n := len([]rune(t)); n < 1 || n > 60 {
			return nil, false
		}
		args["title"] = t
	}
	switch {
	case tracking == "timeOfDay" && a.TargetTime != "":
		m, ok := minutesOfDay(a.TargetTime)
		if !ok || m == 0 {
			return nil, false
		}
		args["target"] = m
	case (tracking == "quantity" || tracking == "duration") && a.Target != nil:
		if !between(a.Target, 1, 1_000_000) {
			return nil, false
		}
		args["target"] = *a.Target
		if a.TargetMax != nil {
			if !between(a.TargetMax, *a.Target, 1_000_000) {
				return nil, false
			}
			args["targetMax"] = *a.TargetMax
		}
	}
	if tracking == "quantity" && a.Unit != nil {
		u := strings.TrimSpace(*a.Unit)
		if len([]rune(u)) > 20 {
			return nil, false
		}
		args["unit"] = u
	}
	if a.WindowStart != "" || a.WindowEnd != "" {
		s, okStart := minutesOfDay(a.WindowStart)
		e, okEnd := minutesOfDay(a.WindowEnd)
		if !okStart || !okEnd || e <= s {
			return nil, false
		}
		args["window"] = map[string]any{"start": a.WindowStart, "end": a.WindowEnd}
	}
	if a.Days != nil {
		seen := map[int]bool{}
		days := []int{}
		for _, d := range a.Days {
			if d < 0 || d > 6 {
				return nil, false
			}
			if !seen[d] {
				seen[d], days = true, append(days, d)
			}
		}
		args["days"] = days
	}
	return args, true
}
