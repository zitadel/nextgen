import { isObject } from "@/lib/json";
import type { BackendError, BackendKind, BackendReason } from "@/lib/backend";

import { rejectionHint } from "./rejection";
import type { Wordings } from "./wording";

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
  "backend-unreachable": {
    hint: "Check your connection and the server URL (ZITADEL_URL or --server).",
  },
  "backend-timeout": {
    hint: "The server accepted the connection but did not answer in time. Check that it is healthy, then retry.",
  },
  "backend-unreadable": {
    hint: "The server answered, but its response could not be read. Check any proxy between you and the server, then retry.",
  },
  "backend-endpoint-missing": {
    hint: "The server and this CLI are different versions; a server from before the API moved under /api/v1 answers every call so. Run the CLI release that matches the server, or upgrade the server.",
  },
  "backend-rejected": rejectionHint,
  "backend-failed": {},
} as const satisfies Wordings<BackendReason | BackendKind, BackendError>;
