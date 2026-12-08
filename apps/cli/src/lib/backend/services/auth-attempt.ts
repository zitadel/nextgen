import type { VerifyAuthAttemptChallengeBody } from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";
import type { ZitadelClient } from "@/lib/backend/client";
import { BackendError } from "@/lib/backend/errors";

/** The factors an attempt can be asked to prove. */
export type AttemptFactor = "identifier" | "password";

/** What answers a challenge: the identifier or the password. */
export type AttemptProof = Readonly<VerifyAuthAttemptChallengeBody>;

/**
 * What proving a factor came to. `rejected` carries the error the server
 * answered with, so a caller that has nothing better to say can throw it.
 */
export type AttemptProofResult = Readonly<
  | {
      outcome: "proved";
    }
  | {
      outcome: "rejected";
      cause: BackendError;
    }
>;

/**
 * Where an attempt is made: in a project, or on the platform, whose attempts
 * are at its own paths (`/platform/auth_attempts`), since the platform is not
 * a project path.
 */
export type AttemptTarget = Readonly<{ projectId: string } | { platform: true }>;

/**
 * Signing in without a browser: opening an auth attempt, proving its factors,
 * and taking the one-time token it ends with.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. Bound to the origin the attempt is made from, which the server
 * checks the attempt against, so a call carries only what is specific to it.
 */
export class AuthAttemptService extends ApiService {
  private readonly origin: string;
  private readonly target: AttemptTarget;

  /**
   * Bind the service to a client, the origin every request names and where
   * the person signs in.
   *
   * @param client - The client every call goes through.
   * @param origin - The origin the attempt is made from: the server's own.
   * @param target - The project the person is signing in to, or the platform.
   */
  constructor(client: ZitadelClient, origin: string, target: AttemptTarget) {
    super(client);
    this.origin = origin;
    this.target = target;
  }

  /**
   * Open an attempt.
   *
   * @returns The attempt's id.
   */
  async open(): Promise<string> {
    const attempt =
      "platform" in this.target
        ? await this.client.createPlatformAuthAttempt({}, this.request())
        : await this.client.createAuthAttempt(this.target.projectId, {}, this.request());
    return attempt.attempt_id;
  }

  /**
   * Prove one factor. The proof must carry the challenge just issued: the
   * server rejects a proof against a re-issued challenge, so issuing and
   * answering belong together.
   *
   * @param attemptId - The attempt to prove it in.
   * @param factor - Which factor is being proved.
   * @param proof - The identifier or the password.
   * @returns Whether the server accepted the proof.
   * @throws BackendError for any failure that is not a rejected proof.
   */
  async prove(
    attemptId: string,
    factor: AttemptFactor,
    proof: AttemptProof,
  ): Promise<AttemptProofResult> {
    const body = {
      method: factor,
    };
    const challenge =
      "platform" in this.target
        ? await this.client.createPlatformAuthAttemptChallenge(attemptId, body, this.request())
        : await this.client.createAuthAttemptChallenge(
            this.target.projectId,
            attemptId,
            body,
            this.request(),
          );
    try {
      await ("platform" in this.target
        ? this.client.verifyPlatformAuthAttemptChallenge(
            attemptId,
            challenge.challenge_id,
            proof,
            this.request(),
          )
        : this.client.verifyAuthAttemptChallenge(
            this.target.projectId,
            attemptId,
            challenge.challenge_id,
            proof,
            this.request(),
          ));
      return {
        outcome: "proved",
      };
    } catch (error) {
      if (error instanceof BackendError && error.serverCode === "att.proof_rejected") {
        return {
          outcome: "rejected",
          cause: error,
        };
      }
      throw error;
    }
  }

  /**
   * Take the one-time token an attempt ends with.
   *
   * @param attemptId - The attempt whose factors were all proved.
   * @returns The handoff token, which becomes a console link or a session.
   */
  async handoff(attemptId: string): Promise<string> {
    const handoff =
      "platform" in this.target
        ? await this.client.createPlatformAuthAttemptHandoff(attemptId, this.request())
        : await this.client.createAuthAttemptHandoff(
            this.target.projectId,
            attemptId,
            this.request(),
          );
    return handoff.handoff_token;
  }

  /**
   * The headers every request of an attempt carries.
   *
   * @returns The request options naming the origin.
   */
  private request(): {
    headers: {
      origin: string;
    };
  } {
    return {
      headers: {
        origin: this.origin,
      },
    };
  }
}
