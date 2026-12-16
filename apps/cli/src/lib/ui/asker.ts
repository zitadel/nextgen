import type { Parsed } from "@zitadel/config/idp";

import { Stdin } from "@/lib/stdin";

import { QuestionError, type QuestionReason } from "./errors";

/** How a script could have answered a question. */
type Way = "none" | "flag" | "stdin" | "flag-or-stdin";

/**
 * The reason for a question nobody answered, by how it could have been
 * answered: first without an example of doing so, then with one. A secret is
 * never a flag, so its flag rows are those without one.
 */
const UNANSWERED: Readonly<
  Record<"question" | "secret", Readonly<Record<Way, readonly [QuestionReason, QuestionReason]>>>
> = {
  question: {
    none: ["question-unanswered", "question-unanswered-example"],
    flag: ["question-unanswered-flag", "question-unanswered-flag-example"],
    stdin: ["question-unanswered-stdin", "question-unanswered-stdin-example"],
    "flag-or-stdin": [
      "question-unanswered-flag-or-stdin",
      "question-unanswered-flag-or-stdin-example",
    ],
  },
  secret: {
    none: ["secret-unanswered", "secret-unanswered-example"],
    flag: ["secret-unanswered", "secret-unanswered-example"],
    stdin: ["secret-unanswered-stdin", "secret-unanswered-stdin-example"],
    "flag-or-stdin": ["secret-unanswered-stdin", "secret-unanswered-stdin-example"],
  },
};

import { type AnyQuestion, DrawnPrompter, type Kind, type Prompter } from "./prompter";
import type {
  Confirmer,
  ConfirmQuestion,
  MultiselectQuestion,
  Optional,
  Questions,
  SecretQuestion,
  SelectQuestion,
  TextQuestion,
  YesNoQuestion,
} from "./questions";

/** What the session says about who can answer, beyond the question itself. */
export type Session = {
  /** Whether a person is at a terminal to be asked. */
  interactive: boolean;
  /** The command's `--force`: it answers a `confirm` without asking. */
  force: boolean;
  /** The stream piped input is read from. Defaults to the process's stdin. */
  stdin?: NodeJS.ReadableStream & { isTTY?: boolean };
  /**
   * Whether a prompt is drawn with clack's guide, the gray `│` down its left
   * side. A wizard's questions sit inside its chain and carry it; a normal
   * command's are the same prompts with nothing beside them.
   */
  guide?: boolean;
  /**
   * Draws a prompt between the caller's own steps: what it does before `draw`
   * opens the chain the prompt belongs to, and what it does once `draw`
   * settles, answered or not, spaces what follows it.
   *
   * @typeParam T - What the prompt resolves to.
   */
  around?: <T>(draw: () => Promise<T>) => Promise<T>;
};

/**
 * The one way the CLI takes input from a person or a script. Every command
 * that needs a value, a choice or a confirmation goes through here, so they
 * all look, feel and fail the same way. It is the only module that imports
 * clack's input prompts, and a test fails if any other file does.
 *
 * The sources are tried in a fixed order, and the first that applies answers:
 *
 * 1. **`given`**, the value the command line already carried (a flag).
 * 2. **Piped stdin**, only when the question sets `stdin` and stdin is not a
 *    terminal. A terminal on stdin means nothing was piped, and reading it
 *    would block forever, so it is never read. An empty pipe that does not
 *    parse is a script that piped nothing, and counts as no pipe.
 * 3. **A prompt**, only when the session is `interactive`. Which prompt is
 *    the command's presentation, not the question's: a wizard's is drawn in
 *    its chain, with the guide beside it, and a normal command's is the same
 *    prompt without.
 * 4. **Otherwise an `E_VALIDATION` error**: "No <name> supplied", with a hint
 *    built from the question's `flag`, whether stdin is accepted and, as an
 *    example, its `retry`; and `retry` as `nextCommands` for an agent to run.
 *
 * What comes back follows the method that was called:
 *
 * - `text` and `secret` return what `parse` produced. `parse` runs on the
 *   value from every source, so a flag, a pipe and a typed answer are held to
 *   one rule, and the caller never parses again. In the prompt it is the
 *   validator that refuses an answer as it is typed. A value from a flag or a
 *   pipe that does not parse is an `E_VALIDATION` error saying why. `secret`
 *   masks what is typed, is never a flag, and is never echoed or put in an
 *   error. With `optional`, the answer may be `undefined`.
 * - `select` returns the chosen option's `value`.
 * - `multiselect` returns the chosen options' `value`s.
 * - `yesNo` returns a boolean. With no one to ask it throws "No <name>
 *   supplied"; `force` never answers it.
 * - `confirm` returns a boolean. The session's `force` (the command's
 *   `--force`) answers it yes without asking. With no one to ask and no
 *   `force`, it throws an `E_CONFIRMATION_REQUIRED` error carrying the
 *   question in `details.question`, for an agent to put to a person.
 *   Only `Consent.request` asks it.
 *
 * Cancelling a prompt (Ctrl-C) throws `E_CANCELLED` instead of returning a
 * sentinel, so a command never carries on with a missing answer, and exits
 * 130 like Ctrl-C anywhere else. A drawn prompt closes its chain with
 * "Cancelled", which is all a person is shown: a cancel is their own
 * decision, not an error. A plain one has no chain to close, so the run says
 * "Cancelled" on a line of its own once the prompt is erased.
 *
 * Each method is the engine with its kind already chosen, which is the only
 * cast in the class: the engine cannot see the question's type, so it returns
 * `unknown` and the kind-to-type mapping the overloads promise is trusted at
 * the method.
 *
 * @example
 * const clientId = await Ui.asker(session).text({
 *   name: "client id",
 *   message: "What is the client ID of your Google OAuth app?",
 *   flag: "--client-id",
 *   parse: parseClientId,
 *   given: flags["client-id"],
 * });
 */
export class Asker implements Questions, Confirmer {
  private readonly session: Session;
  private readonly prompt: Prompter;

  private constructor(session: Session, prompt: Prompter) {
    this.session = session;
    this.prompt = prompt;
  }

  /**
   * The questions as a session asks them. Commands get one from `this.ask`,
   * which the UI builds from the run's audience and its presentation; it takes
   * the session as an argument so it can be tested without a terminal.
   *
   * @param session - Who can answer, and how a prompt is drawn.
   * @returns The questions, bound to the session.
   */
  static for(session: Session): Asker {
    return new Asker(session, new DrawnPrompter(session.guide ?? true));
  }

  /** Free text. With `optional`, `undefined` when nothing was given. */
  text<T>(question: TextQuestion<T> & Optional): Promise<T | undefined>;
  text<T>(question: TextQuestion<T>): Promise<T>;
  text<T>(question: TextQuestion<T> & { optional?: boolean }): Promise<T | undefined> {
    return this.ask("text", question) as Promise<T | undefined>;
  }

  /** Masked text, never a flag, never echoed. */
  secret<T>(question: SecretQuestion<T> & Optional): Promise<T | undefined>;
  secret<T>(question: SecretQuestion<T>): Promise<T>;
  secret<T>(question: SecretQuestion<T> & { optional?: boolean }): Promise<T | undefined> {
    return this.ask("secret", question) as Promise<T | undefined>;
  }

  /**
   * One of several options.
   *
   * @param question - What is asked, with its options.
   * @returns The chosen option's value.
   */
  select<V>(question: SelectQuestion<V>): Promise<V> {
    return this.ask("select", question) as Promise<V>;
  }

  /**
   * Any number of several options.
   *
   * @param question - What is asked, with its options.
   * @returns The chosen options' values.
   */
  multiselect<V>(question: MultiselectQuestion<V>): Promise<V[]> {
    return this.ask("multiselect", question) as Promise<V[]>;
  }

  /**
   * Yes or no, about nothing destructive. `--force` never answers it.
   *
   * @param question - What is asked.
   * @returns Whether the answer is yes.
   */
  yesNo(question: YesNoQuestion): Promise<boolean> {
    return this.ask("yes-no", question) as Promise<boolean>;
  }

  /**
   * Agreement to a destructive action, which the session's `force` gives
   * without asking.
   *
   * @param question - What is asked.
   * @returns Whether the action may go ahead.
   */
  confirm(question: ConfirmQuestion): Promise<boolean> {
    return this.ask("confirm", question) as Promise<boolean>;
  }

  /**
   * The engine: finds the answer in the order of sources the class documents.
   *
   * @param kind - Which question this is.
   * @param q - The question.
   * @returns The answer, whose type the calling method promises.
   * @throws {QuestionError} `E_VALIDATION` when there is no answer, or one that
   *   does not parse; `E_CONFIRMATION_REQUIRED` for a `confirm` with no one to ask.
   */
  private async ask(kind: Kind, q: AnyQuestion): Promise<unknown> {
    const stdin = this.session.stdin ?? process.stdin;

    if (kind === "confirm") {
      if (this.session.force) {
        return true;
      }
      if (!this.session.interactive) {
        throw new QuestionError(`Cannot ${q.name} without --force in non-interactive mode`, {
          reason: "question-unconfirmed",
          details: { question: q.message },
          advice: { retry: q.retry },
        });
      }
      return this.drawn(() => {
        return this.prompt.confirm(q);
      });
    }

    if (kind === "yes-no") {
      if (!this.session.interactive) {
        throw this.unsupplied(kind, q);
      }
      return this.drawn(() => {
        return this.prompt.confirm(q);
      });
    }

    if (kind === "select" || kind === "multiselect") {
      if (!this.session.interactive) {
        throw this.unsupplied(kind, q);
      }
      return this.drawn(() => {
        return kind === "select" ? this.prompt.select(q) : this.prompt.multiselect(q);
      });
    }

    const parse =
      q.parse ??
      ((raw: string): Parsed<unknown> => {
        return {
          ok: true,
          value: raw,
        };
      });
    const accept = (raw: string): unknown => {
      const parsed = parse(raw);
      if (!parsed.ok) {
        throw this.refusal(q, parsed.problem);
      }
      return parsed.value;
    };
    if (q.given !== undefined) {
      return accept(q.given);
    }
    if (q.stdin === true && !stdin.isTTY) {
      const piped = await Stdin.on(stdin).read();
      const parsed = parse(piped);
      if (parsed.ok) {
        return parsed.value;
      }
      if (piped.trim() !== "") {
        throw this.refusal(q, parsed.problem);
      }
    }
    if (q.optional === true) {
      return undefined;
    }
    if (!this.session.interactive) {
      throw this.unsupplied(kind, q);
    }
    const validate = (value: string | undefined): string | undefined => {
      const parsed = parse(value ?? "");
      return parsed.ok ? undefined : parsed.problem;
    };
    const typed = await this.drawn(() => {
      return kind === "secret" ? this.prompt.secret(q, validate) : this.prompt.text(q, validate);
    });
    return accept(typed);
  }

  /**
   * The refusal of an answer that does not parse.
   *
   * @param q - The question that was answered.
   * @param problem - What is wrong with the answer.
   * @returns The error to throw.
   */
  private refusal(q: AnyQuestion, problem: string): QuestionError {
    return new QuestionError(problem, {
      reason: "question-invalid",
      advice: { retry: q.retry },
    });
  }

  /**
   * The refusal for a question nobody answered and nobody can be asked: "No
   * <name> supplied", with the ways a script could have supplied it. A secret
   * is never a flag, whatever the question says, because that would put it in
   * shell history, a process listing and CI logs.
   *
   * @param kind - Which question this is.
   * @param q - The question that went unanswered.
   * @returns The error to throw.
   */
  private unsupplied(kind: Kind, q: AnyQuestion): QuestionError {
    const isText = kind === "text" || kind === "secret";
    const flag = kind === "secret" ? undefined : q.flag;
    const stdin = isText && q.stdin === true;
    const way: Way =
      flag !== undefined && stdin
        ? "flag-or-stdin"
        : flag !== undefined
          ? "flag"
          : stdin
            ? "stdin"
            : "none";
    const [plain, withExample] = UNANSWERED[kind === "secret" ? "secret" : "question"][way];

    return new QuestionError(`No ${q.name} supplied`, {
      reason: isText && q.retry !== undefined ? withExample : plain,
      advice: {
        flag,
        retry: q.retry,
      },
    });
  }

  /**
   * Draws a prompt inside the session's hook. The hook sees the prompt throw
   * too, so a spinner paused for the prompt is never left paused.
   *
   * @param draw - Draws the prompt.
   * @returns What the prompt resolved to.
   */
  private async drawn<T>(draw: () => Promise<T>): Promise<T> {
    if (this.session.around === undefined) {
      return draw();
    }
    return this.session.around(draw);
  }
}
