import { pbkdf2 } from "node:crypto";
import { promisify } from "node:util";

const derive = promisify(pbkdf2);

/** The built-in sign-up challenge as a step or a sign-up call hands it out. */
export interface PowChallenge {
  protocol: string;
  challenge_id: string;
  profile_id: string;
  salt: string;
  nonce: string;
  key_prefix: string;
  expires_at: string;
}

/**
 * Solve the built-in sign-up challenge (`signup_pow`, provider `zitadel_pow`)
 * as `<zitadel-login>` does in the browser: try counters 0 to 511, derive 32
 * bytes with PBKDF2-HMAC-SHA256 (5000 iterations) over nonce || uint32_be(n),
 * and return the first whose prefix matches. The wire rules are in the
 * OpenAPI `pow-challenge` component; the browser twin is
 * `packages/components/src/orchestrator/signup-pow.ts`.
 */
export async function solveSignupPow(
  challenge: PowChallenge,
  signal?: AbortSignal,
): Promise<string> {
  if (
    challenge.protocol !== "zitadel_pow_poc_v1" ||
    challenge.profile_id !== "pbkdf2_sha256_5000_l1"
  ) {
    throw new Error(
      `the sign-up challenge uses ${challenge.protocol}/${challenge.profile_id}, which the checks cannot solve`,
    );
  }
  const salt = Buffer.from(challenge.salt, "hex");
  const prefix = Buffer.from(challenge.key_prefix, "hex");
  const input = Buffer.alloc(20);
  Buffer.from(challenge.nonce, "hex").copy(input);
  for (let trial = 0; trial < 512; trial += 1) {
    signal?.throwIfAborted();
    input.writeUInt32BE(trial, 16);
    const derived = await derive(input, salt, 5000, 32, "sha256");
    signal?.throwIfAborted();
    if (derived.subarray(0, prefix.length).equals(prefix)) {
      return JSON.stringify({
        protocol: challenge.protocol,
        challenge_id: challenge.challenge_id,
        derived_key: derived.toString("hex"),
      });
    }
  }
  throw new Error("the sign-up challenge had no solution in 512 tries");
}
