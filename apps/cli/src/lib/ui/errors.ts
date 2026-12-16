import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

/**
 * Why a question got no usable answer, as the CLI words it. A question nobody
 * answered is named by the ways a script could have answered it, and by
 * whether the question carries an example of doing so.
 */
export type QuestionReason =
  | "question-unconfirmed"
  | "question-invalid"
  | "question-unanswered"
  | "question-unanswered-example"
  | "question-unanswered-flag"
  | "question-unanswered-flag-example"
  | "question-unanswered-stdin"
  | "question-unanswered-stdin-example"
  | "question-unanswered-flag-or-stdin"
  | "question-unanswered-flag-or-stdin-example"
  | "secret-unanswered"
  | "secret-unanswered-example"
  | "secret-unanswered-stdin"
  | "secret-unanswered-stdin-example";

/**
 * A question that got no usable answer.
 *
 * @remarks
 * It says which question and how it could have been answered; what to tell the
 * reader is the CLI's, by `reason`.
 */
export class QuestionError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "QuestionError";

  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode;

  /**
   * Why there is no answer.
   */
  override readonly reason: QuestionReason;

  readonly #facts: Readonly<Record<string, unknown>>;
  readonly #advice: Readonly<Record<string, unknown>>;

  /**
   * Make the failure of one question.
   *
   * @param message - What went wrong.
   * @param options - Why, the facts a report shows, and those only the wording reads.
   */
  constructor(
    message: string,
    options: {
      readonly reason: QuestionReason;
      readonly details?: Readonly<Record<string, unknown>>;
      readonly advice?: Readonly<Record<string, unknown>>;
    },
  ) {
    super(message);
    this.code =
      options.reason === "question-unconfirmed" ? "E_CONFIRMATION_REQUIRED" : "E_VALIDATION";
    this.reason = options.reason;
    this.#facts = options.details ?? {};
    this.#advice = options.advice ?? {};
  }

  /**
   * The facts a `--json` reader gets.
   *
   * @returns The facts, none when it was made with none.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return this.#facts;
  }

  /**
   * The facts only the CLI's wording reads.
   *
   * @returns The facts, none when it was made with none.
   */
  override get adviceFacts(): Readonly<Record<string, unknown>> {
    return this.#advice;
  }
}
