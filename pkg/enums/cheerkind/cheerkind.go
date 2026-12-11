// Package cheerkind enumerates the cheers one friend can send another.
package cheerkind

const (
	KeepGoing = "keepGoing"
	Proud     = "proud"
	HighFive  = "highFive"
	// Nudge asks a friend to check in today.
	Nudge = "nudge"
)

func Values() []string { return []string{KeepGoing, Proud, HighFive, Nudge} }

// PushBody is the push notification text for a cheer of kind from name. It never carries habit or health data,
// because it shows on the lock screen.
func PushBody(kind, name string) string {
	switch kind {
	case Proud:
		return name + " is proud of you 🌟"
	case HighFive:
		return name + " sent you a high five 🙌"
	case Nudge:
		return name + " is cheering you on to check in today 🌱"
	default:
		return name + " says keep going! 💪"
	}
}
