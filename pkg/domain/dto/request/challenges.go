package request

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/challengestatus"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
)

// CreateChallengeReq is POST /challenges: invite a friend to keep one of your habits for Days days.
type CreateChallengeReq struct {
	FriendID string `json:"friendId"`
	Days     int    `json:"days"`
	HabitID  string `json:"habitId"`
}

func (r *CreateChallengeReq) Validate() apperrors.IHttpError {
	lengths := []any{}
	for _, d := range challengestatus.Lengths() {
		lengths = append(lengths, d)
	}
	return toHTTPError(validation.Errors{
		"friendId": validation.Validate(r.FriendID, validation.Required.Error("friendId is required")),
		"days":     validation.Validate(r.Days, validation.Required.Error("days is required"), validation.In(lengths...).Error("days must be 7 or 30")),
		"habitId":  validation.Validate(r.HabitID, validation.Required.Error("habitId is required")),
	}.Filter())
}

// AcceptChallengeReq is POST /challenges/:id/accept: the invited friend picks their own habit.
type AcceptChallengeReq struct {
	ID      string `json:"-"`
	HabitID string `json:"habitId"`
}

func (r *AcceptChallengeReq) Validate() apperrors.IHttpError {
	return toHTTPError(validation.Errors{
		"habitId": validation.Validate(r.HabitID, validation.Required.Error("habitId is required")),
	}.Filter())
}
