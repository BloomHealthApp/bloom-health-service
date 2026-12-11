// Package challengestatus enumerates the states of a challenge between two friends.
package challengestatus

const (
	// Pending: the invite is waiting for the friend to accept or decline.
	Pending = "pending"
	// Active: both picked a habit; it runs from startDate through endDate.
	Active = "active"
	// Completed: every member's local date is past endDate.
	Completed = "completed"
	Declined  = "declined"
	// Cancelled: a member left before the end, or the creator withdrew the invite.
	Cancelled = "cancelled"
)

// Open reports whether a challenge in status s still counts toward the per-user limit.
func Open(s string) bool { return s == Pending || s == Active }

// Lengths are the allowed challenge lengths in days.
func Lengths() []int { return []int{7, 30} }
