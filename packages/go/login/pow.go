package login

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"go.zitadel.com/zitadel/v5/api"
)

// The sign-up gate's protocol, as the server issues it. A challenge naming
// anything else is one this solver was not written for, and guessing at it
// would send a proof the server refuses anyway.
const powProtocol = "zitadel_pow_poc_v1"

// powProfiles are the server's puzzle profiles: the KDF is fixed and the
// level sets how many counters a solution may hide behind. Listing them
// rather than parsing the id means a profile added later fails loudly here
// instead of being solved with the wrong cost.
var powProfiles = map[string]struct{ iterations, trials int }{
	"pbkdf2_sha256_5000_l1": {5000, 512},
	"pbkdf2_sha256_5000_l2": {5000, 1024},
	"pbkdf2_sha256_5000_l3": {5000, 2048},
	"pbkdf2_sha256_5000_l4": {5000, 4096},
}

// solvePoW answers the sign-up gate's puzzle: find the counter whose derived
// key starts with the prefix the challenge names, and hand back the proof the
// server verifies.
//
// The browser widget solves this with Web Crypto, which is the point of the
// gate: the cost falls on whoever is signing up. A server-rendered login has
// no browser to spend, so the app server pays instead — at level 1, up to 512
// PBKDF2-SHA256 runs of 5000 iterations, a fraction of a second. That weakens
// the gate as a bot signal, which is the trade a no-JavaScript sign-up makes.
func solvePoW(c api.PowChallenge) (string, error) {
	if c.Protocol != powProtocol {
		return "", fmt.Errorf("login: proof of work: unknown protocol %q", c.Protocol)
	}
	profile, ok := powProfiles[c.ProfileID]
	if !ok {
		return "", fmt.Errorf("login: proof of work: unsupported profile %q", c.ProfileID)
	}
	salt, err := hex.DecodeString(c.Salt)
	if err != nil {
		return "", fmt.Errorf("login: proof of work: salt: %w", err)
	}
	nonce, err := hex.DecodeString(c.Nonce)
	if err != nil {
		return "", fmt.Errorf("login: proof of work: nonce: %w", err)
	}

	// The puzzle input is the nonce with a big-endian counter appended; the
	// solution is the counter whose key the challenge already committed to.
	input := make([]byte, len(nonce)+4)
	copy(input, nonce)
	for counter := range uint32(profile.trials) {
		binary.BigEndian.PutUint32(input[len(nonce):], counter)
		key, err := pbkdf2.Key(sha256.New, string(input), salt, profile.iterations, 32)
		if err != nil {
			return "", fmt.Errorf("login: proof of work: %w", err)
		}
		if !strings.EqualFold(hex.EncodeToString(key[:16]), c.KeyPrefix) {
			continue
		}
		proof, err := json.Marshal(map[string]string{
			"protocol":     c.Protocol,
			"challenge_id": c.ChallengeID,
			"derived_key":  hex.EncodeToString(key),
		})
		if err != nil {
			return "", fmt.Errorf("login: proof of work: %w", err)
		}
		return string(proof), nil
	}
	return "", fmt.Errorf("login: proof of work: no solution for challenge %s within %d trials", c.ChallengeID, profile.trials)
}

// solveGates answers every puzzle a step announces, keyed as the submit body
// wants them. A gate with no challenge is one the step only announced: the
// puzzle comes with a step read, not with the step that offered the action.
func solveGates(gates api.FlowStepGates) (api.FlowSubmitRequestGateProofs, error) {
	var proofs api.FlowSubmitRequestGateProofs
	for name, gate := range gates {
		challenge, ok := gate.Challenge.Get()
		if !ok {
			continue
		}
		proof, err := solvePoW(challenge)
		if err != nil {
			return nil, err
		}
		if proofs == nil {
			proofs = api.FlowSubmitRequestGateProofs{}
		}
		proofs[name] = proof
	}
	return proofs, nil
}
