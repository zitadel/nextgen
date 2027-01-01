package domain

// SignupChallengeProofOfWork is the built-in proof of work.
const SignupChallengeProofOfWork = "zitadel_pow"

// SignupChallengeRecord separates the public puzzle from encrypted verification data.
// Each sign-up keeps one live challenge for as long as it is valid.
type SignupChallengeRecord struct {
	ProjectID string
	AttemptID string
	ID        string
	ExpiresAt int64
	Payload   string
	Public    string
}

// SignupLimits is the one-minute budget of one sign-up, shared by all server replicas.
type SignupLimits struct {
	ProjectID   string
	AttemptID   string
	WindowStart int64
	Issued      int64
	Verified    int64
}
