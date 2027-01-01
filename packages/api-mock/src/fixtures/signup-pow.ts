import type { CreateSignIn200CaptchaChallenge } from "@zitadel/api/generated/model";

// Counter-zero fixture from the MIT protocol vectors. Never production puzzle
// material: keeping the mock cheap lets UI tests exercise the real Web Crypto path.
export function signupChallenge(attemptId: string): CreateSignIn200CaptchaChallenge {
  return {
    protocol: "zitadel_pow_poc_v1",
    challenge_id: `ch_mock_${attemptId}`,
    profile_id: "pbkdf2_sha256_5000_l1",
    salt: "101112131415161718191a1b1c1d1e1f",
    nonce: "a1a2a3a4a5a6a7a8a9aaabacadaeafb0",
    key_prefix: "d6b43ed560963f8eb291c574c7bc85c9",
    expires_at: new Date(Date.now() + 300_000).toISOString(),
  };
}
export function signupProof(attemptId: string | undefined): string {
  if (!attemptId) throw new Error("a sign-up needs the attempt it was asked for with");
  return JSON.stringify({
    protocol: "zitadel_pow_poc_v1",
    challenge_id: `ch_mock_${attemptId}`,
    derived_key: "d6b43ed560963f8eb291c574c7bc85c9f8103b0489db4f1a4416d8d203b44d36",
  });
}
export function validSignupProof(proof: string | undefined, attemptId: string): boolean {
  try {
    const got = JSON.parse(proof ?? "");
    const want = JSON.parse(signupProof(attemptId));
    return (
      got.protocol === want.protocol &&
      got.challenge_id === want.challenge_id &&
      got.derived_key === want.derived_key
    );
  } catch {
    return false;
  }
}
