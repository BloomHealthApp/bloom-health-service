package response

// ChallengeResponse is {"status":"sent","challengeId":"..."} returned by the sign-up and sign-in requests. Sign-in
// also returns `maskedEmail` (see utils.MaskEmail), the address the code went to.
type ChallengeResponse struct {
	Status      string `json:"status"`
	ChallengeID string `json:"challengeId"`
	MaskedEmail string `json:"maskedEmail,omitempty"`
}
