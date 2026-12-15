import { type BackendError, UnavailableError, type UnavailableReason } from "@/lib/backend";
import { isObject } from "@/lib/json";

import type { Advice, Wordings } from "./wording";

/** What to do about a request that got no usable response, by its reason. */
const NETWORK_HINTS: Record<UnavailableReason, string> = {
  unreachable: "Check your connection and the server URL (ZITADEL_URL or --server).",
  timeout:
    "The server accepted the connection but did not answer in time. Check that it is healthy, then retry.",
  unreadable:
    "The server answered, but its response could not be read. Check any proxy between you and the server, then retry.",
};

/** What the CLI says of each reason the backend refuses of its own accord. */
export const BACKEND_WORDINGS = {
  "backend-flow-unnamed": {
    hint: "Run `flow-definition list` to see the flows this project has.",
  },
  "backend-method-not-offered": {
    hint: "Pass -X with one of {offered}.",
  },
  "backend-operation-method": {
    hint: "Leave out -X, or pass -X {method}.",
  },
  "backend-operation-unknown": (error: BackendError) => {
    const near = isObject(error.details) ? error.details.near : undefined;
    if (Array.isArray(near) && near.length > 0) {
      return {
        hint: "Did you mean {near}? List them all with `zitadel api ls`.",
        values: { near: near.join(", ") },
      };
    }

    return { hint: "List them with `zitadel api ls`, or give a path such as /users/query." };
  },
  "backend-path-unknown": {
    hint: "List the paths with `zitadel api ls`.",
  },
  "backend-release-revoked": {
    hint: "A revoked release can never be served again. Change the configuration so it builds a new release.",
  },
  "backend-schema-unnamed": {
    hint: "Run `schema list` to see the object types this project has.",
  },
  "backend-team-unnamed": {
    hint: "Run `team list` to see the teams this project has.",
  },
  "backend-user-ambiguous": {
    hint: "Name the user by their id instead. Run `user list` to find it.",
  },
  "backend-user-too-long": {
    hint: "Name the user by their id instead. Run `user list` to find it.",
  },
  "backend-user-unnamed": {
    hint: "Run `user list` to see the users this project has.",
  },
  "backend-variable-unset": (error: BackendError) => {
    if (isObject(error.details) && error.details.kind === "preview") {
      return { hint: "A name has a preview value only once one is set with `--preview`." };
    }

    return { hint: "Set one with `variable set`." };
  },
} as const satisfies Wordings<NonNullable<BackendError["refused"]>, BackendError>;

/**
 * What the CLI says of a failure of the backend: its own refusal by reason,
 * why a request got no answer, or what the server's refusal names.
 *
 * @param error - The failure.
 * @returns The advice, none when there is nothing to add.
 */
export function backendAdvice(error: BackendError): Advice {
  if (error.refused !== undefined) {
    const wording = BACKEND_WORDINGS[error.refused];

    return typeof wording === "function" ? wording(error) : wording;
  }
  if (error instanceof UnavailableError && error.reason !== undefined) {
    return { hint: NETWORK_HINTS[error.reason] };
  }
  if (error.status === undefined || error.url === undefined) {
    return {};
  }
  if (error.status === 404) {
    // A 404 carrying the platform's error envelope is a domain-level miss from
    // a real Zitadel API, except `req.not_found`, which the server answers for
    // a path no operation of its version has (ADR 076).
    if (error.serverCode === "req.not_found") {
      return {
        hint: "The server and this CLI are different versions; a server from before the API moved under /api/v1 answers every call so. Run the CLI release that matches the server, or upgrade the server.",
      };
    }

    return {};
  }
  // The platform names the fields it rejected, and the message does not
  // repeat them: `idp.field_immutable` says only "the field is fixed for the
  // life of the connection", which leaves the reader to guess which of a
  // connection document's fields it meant. Promoting them to the hint puts
  // the answer where the failure is read, not only in `--json`. The same
  // goes for what a refusal says is missing: `idp.endpoints_partial` names
  // the endpoints a connection left out only in `missing`.
  const fields = listedInDetails(error.body, "fields");
  const missing = listedInDetails(error.body, "missing");
  const resources = rejectedResources(error.body);
  const hint = [
    ...(resources.length > 0 ? [`${resources.join("; ")}.`] : []),
    ...(fields.length > 0
      ? [
          `The server rejected ${new Intl.PluralRules("en").select(fields.length) === "one" ? "this field" : "these fields"}: ${fields.join(", ")}.`,
        ]
      : []),
    ...(missing.length > 0
      ? [
          `The server reports ${new Intl.PluralRules("en").select(missing.length) === "one" ? "this endpoint" : "these endpoints"} missing: ${missing.join(", ")}.`,
        ]
      : []),
  ].join(" ");

  return hint === "" ? {} : { hint };
}

/**
 * The names a platform error envelope lists under `key`, if any: the dotted
 * field paths it blames (`fields`), or what it reports missing (`missing`).
 *
 * The envelope nests them under `details`, and the server wraps its own
 * `details` map in the response's `details` field, so the names arrive at
 * `body.details.details.<key>`. Both depths are read: the extra wrapper is
 * the serialiser's doing rather than part of the contract, and a reader that
 * insisted on it would go silent the day it goes away.
 */
function listedInDetails(
  body: unknown,
  key: "fields" | "missing",
  seen = new Set<string>(),
  depth = 0,
): string[] {
  if (depth >= 4 || !isObject(body)) {
    return [...seen];
  }
  const listed = (body as Record<string, unknown>)[key];
  if (Array.isArray(listed)) {
    for (const name of listed) {
      if (typeof name === "string" && name !== "") {
        seen.add(name);
      }
    }
  }

  return listedInDetails((body as { details?: unknown }).details, key, seen, depth + 1);
}

/**
 * The resources a refusal names, one line each: `<kind> <handle>: <message>`.
 * A rejected release carries the reason per schema or flow under
 * `details.resources`, and the top-level message only says the release was
 * invalid, so without these lines the reason shows only in `--json`. A flow
 * keeps its reason in the resource's own `details.details`, behind a generic
 * message, so that text is appended when the message does not already hold it.
 * A connection names what it refused there too, as a list: the fields an
 * `idp.field_immutable` blames, or the endpoints an `idp.endpoints_partial`
 * reports missing. Those are appended the same way.
 */
function rejectedResources(body: unknown, depth = 0): readonly string[] {
  if (depth >= 4 || !isObject(body)) {
    return [];
  }
  const listed = (body as Record<string, unknown>).resources;
  if (Array.isArray(listed)) {
    return listed.flatMap((item) => {
      return resourceLine(item) ?? [];
    });
  }
  return rejectedResources((body as { details?: unknown }).details, depth + 1);
}

function resourceLine(item: unknown): string | undefined {
  if (!isObject(item)) {
    return undefined;
  }
  const { kind, handle, message, details } = item as Record<string, unknown>;
  const reason = typeof message === "string" ? message : "";
  const nested = isObject(details) ? (details as Record<string, unknown>).details : undefined;
  const detail =
    typeof nested === "string"
      ? nested
      : [...listedInDetails(details, "fields"), ...listedInDetails(details, "missing")].join(", ");
  const text =
    detail === "" || reason.includes(detail) ? reason : [reason, detail].filter(Boolean).join(": ");
  if (text === "") {
    return undefined;
  }
  const subject = [kind, handle]
    .filter((part) => {
      return typeof part === "string" && part !== "";
    })
    .join(" ");

  return subject === "" ? text : `${subject}: ${text}`;
}
