package request

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/cheerkind"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
)

// SendCheerReq is POST /friends/:userId/cheers.
type SendCheerReq struct {
	FriendID string `json:"-"`
	Kind     string `json:"kind"`
}

// Validate checks the kind is one of cheerkind.Values().
func (r *SendCheerReq) Validate() apperrors.IHttpError {
	kinds := []any{}
	for _, k := range cheerkind.Values() {
		kinds = append(kinds, k)
	}
	return toHTTPError(validation.Errors{
		"kind": validation.Validate(r.Kind, validation.Required.Error("kind is required"),
			validation.In(kinds...).Error("kind must be keepGoing, proud, highFive or nudge")),
	}.Filter())
}
