import { z } from "zod";

import { filled, type Refused } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { isLoopbackHost } from "@/lib/server/host";
import type { Questions } from "@/lib/ui";

import { PRESET_PROFILES } from "./create-preset";

/** Sentinel for “Custom…” in a redirect choice list. */
const CUSTOM = "__custom__" as const;

/** How a redirect URI that fails web rules is refused. */
const REDIRECT_URI_INVALID_REFUSAL = {
  message: "{problem}",
  hint: "Fix --redirect-uri and run again.",
} as const satisfies Refusal;

/** How a duplicate redirect URI is refused. */
const REDIRECT_URI_DUPLICATE_REFUSAL = {
  message: "That redirect URI is already listed",
  hint: "Pass each --redirect-uri only once.",
} as const satisfies Refusal;

/** How a missing redirect URI list is refused. */
const REDIRECT_URI_MISSING_REFUSAL = {
  message: "Missing required flag --redirect-uri (repeat for more)",
  hint: "Pass at least one --redirect-uri.",
} as const satisfies Refusal;

/** How a pick that repeats an already-chosen redirect is refused. */
const REDIRECT_URI_ALREADY_CHOSEN_REFUSAL = {
  message: "That redirect URI is already listed",
  hint: "Pick a different callback URL.",
} as const satisfies Refusal;

/** How an invalid interactive redirect pick is refused. */
const REDIRECT_URI_PROMPT_INVALID_REFUSAL = {
  message: "{problem}",
  hint: "Pick a different callback URL.",
} as const satisfies Refusal;

/**
 * Whether a redirect URI is valid for a website callback. Aligns with domain
 * `validateRedirectURI` for https and loopback http (native private-use waits
 * for unlock).
 *
 * @param value - The URI as typed.
 * @returns Why it is refused, or undefined when it is fine.
 */
function redirectUriProblem(value: string): string | undefined {
  const trimmed = value.trim();
  if (trimmed === "") {
    return "Enter a sign-in callback URL";
  }
  if (trimmed.includes("#")) {
    return "A redirect URI may not have a fragment";
  }
  if (!URL.canParse(trimmed)) {
    return "Enter a full URL, starting with the scheme, e.g. https://app.example.com/callback";
  }
  const parsed = new URL(trimmed);
  if (parsed.hash !== "") {
    return "A redirect URI may not have a fragment";
  }
  if (parsed.protocol === "https:") {
    return undefined;
  }
  if (parsed.protocol === "http:" && isLoopbackHost(parsed.hostname)) {
    return undefined;
  }
  return "Sign-in callback must be an https URL, or http on localhost / 127.0.0.0/8";
}

/**
 * Keeps the redirect URI as the person typed it (trim + drop C0 controls
 * only). The server stores validated strings without WHATWG href rewriting.
 *
 * @param value - A URI that already passed {@link redirectUriProblem}.
 * @returns The cleaned URI.
 */
function normalizeRedirectUri(value: string): string {
  return value.trim().replaceAll(/[\u0000-\u001F\u007F]/gu, "");
}

/**
 * Flag-level redirect parse for website callbacks.
 */
export const REDIRECT_URI = {
  schema: filled.pipe(
    z.string().refine((value) => {
      return redirectUriProblem(value) === undefined;
    }, "it is not a full URL"),
  ),
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Pass a full URL, starting with the scheme.",
  },
} as const satisfies Refused<string>;

/**
 * Flag-level origin parse (values are refused at settle until spa unlocks).
 */
export const ORIGIN = {
  schema: filled,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Origins are coming soon with --preset spa. Drop --origin for --preset web.",
  },
} as const satisfies Refused<string>;

/** Options for {@link askSuggestedValue}. */
type SuggestedValueAsk = Readonly<{
  name: string;
  message: string;
  flag: string;
  suggestions: readonly string[];
  /** Custom… text-field placeholder when not picking a listed suggestion. */
  customPlaceholder: string;
  already: readonly string[];
  problem: (value: string) => string | undefined;
  normalize: (value: string) => string;
}>;

/**
 * Asks for one value from a suggestion list plus Custom…. Already-chosen
 * values are omitted from the list so a second pick cannot abort the run.
 *
 * @param ask - The command's questions.
 * @param opts - Suggestions, validation, and messages.
 * @returns The chosen, normalized value.
 */
async function askSuggestedValue(ask: Questions, opts: SuggestedValueAsk): Promise<string> {
  const suggestions = opts.suggestions.filter((value) => {
    return !opts.already.includes(opts.normalize(value));
  });
  const picked = await ask.select({
    name: opts.name,
    message: opts.message,
    flag: opts.flag,
    options: [
      ...suggestions.map((value) => {
        return { value, label: value };
      }),
      { value: CUSTOM, label: "Custom…" },
    ],
  });
  const raw =
    picked === CUSTOM
      ? await ask.text({
          name: opts.name,
          message: opts.message,
          flag: opts.flag,
          placeholder: opts.customPlaceholder,
          parse: (value) => {
            const problem = opts.problem(value);
            if (problem !== undefined) {
              return { ok: false, problem };
            }
            const normalized = opts.normalize(value);
            if (opts.already.includes(normalized)) {
              return { ok: false, problem: REDIRECT_URI_ALREADY_CHOSEN_REFUSAL.message };
            }
            return { ok: true, value: normalized };
          },
        })
      : opts.normalize(String(picked));
  if (opts.already.includes(raw)) {
    throw refusalError(REDIRECT_URI_ALREADY_CHOSEN_REFUSAL, {});
  }
  const problem = opts.problem(raw);
  if (problem !== undefined) {
    throw refusalError(REDIRECT_URI_PROMPT_INVALID_REFUSAL, { problem });
  }
  return opts.normalize(raw);
}

/**
 * Validates flag redirect URIs for a website callback.
 *
 * @param values - The URIs from `--redirect-uri`.
 * @returns The URIs as a non-empty tuple.
 */
export function validatedRedirects(values: readonly string[]): readonly [string, ...string[]] {
  const uris: string[] = [];
  for (const value of values) {
    const problem = redirectUriProblem(value);
    if (problem !== undefined) {
      throw refusalError(REDIRECT_URI_INVALID_REFUSAL, { problem });
    }
    const normalized = normalizeRedirectUri(value);
    if (uris.includes(normalized)) {
      throw refusalError(REDIRECT_URI_DUPLICATE_REFUSAL, {});
    }
    uris.push(normalized);
  }
  const [first, ...rest] = uris;
  if (first === undefined) {
    throw refusalError(REDIRECT_URI_MISSING_REFUSAL, {});
  }
  return [first, ...rest];
}

/**
 * Asks for at least one redirect URI from the web suggestion list, then
 * optional more.
 *
 * @param ask - The command's questions.
 * @returns The URIs.
 */
export async function askRedirects(ask: Questions): Promise<readonly [string, ...string[]]> {
  const profile = PRESET_PROFILES.web;
  const suggestions = profile.redirectSuggestions;
  const first = await askSuggestedValue(ask, {
    name: "redirect URI",
    message: "What is your app's sign-in callback URL?",
    flag: "--redirect-uri",
    suggestions,
    customPlaceholder: profile.customPlaceholder,
    already: [],
    problem: redirectUriProblem,
    normalize: normalizeRedirectUri,
  });
  const uris = [first];
  while (
    await ask.yesNo({
      name: "another redirect URI",
      message: "Add another redirect URI?",
      initialValue: false,
    })
  ) {
    uris.push(
      await askSuggestedValue(ask, {
        name: "redirect URI",
        message: "What is your app's sign-in callback URL?",
        flag: "--redirect-uri",
        suggestions,
        customPlaceholder: profile.customPlaceholder,
        already: uris,
        problem: redirectUriProblem,
        normalize: normalizeRedirectUri,
      }),
    );
  }
  return uris as [string, ...string[]];
}
