import type { AnyRouter } from "@tanstack/react-router";
import { operations } from "@zitadel/api/generated/operations";

import { onAnswered } from "@/api/zitadel";

import { pageView } from "./page-views";
import { type AnalyticsProperties, sendEvent } from "./send";

/** The operations that change something, by the name the client calls them. */
let writes: ReadonlySet<string> | undefined;

/**
 * Whether `operation` changes something, as the API's own operation table
 * says: a query sent as a `POST` is a read, so the method does not tell.
 */
function isWrite(operation: string): boolean {
  writes ??= new Set(
    operations
      .filter(({ readOnly }) => !readOnly)
      .map(({ id }) => id.charAt(0).toLowerCase() + id.slice(1)),
  );
  return writes.has(operation);
}

/**
 * Sends `completed_action` for every change the server confirmed (Console ADR
 * 0008): `operation` is the API operation's name (`createUser`), which the
 * API contract owns and no screen does, and `page` and `view` say where it
 * was done from. No screen has code for it, so a new form is covered once it
 * calls the API. A read sends nothing, and neither does a call the server
 * refused. Nothing of the request or its answer is ever sent.
 *
 * @returns Stops the reporting.
 */
export function watchActions(
  router: AnyRouter,
  send: (event: string, properties: AnalyticsProperties) => void = sendEvent,
  subscribe: (listener: (operation: string) => void) => () => void = onAnswered,
): () => void {
  return subscribe((operation) => {
    if (!isWrite(operation)) return;
    const { page, view } = pageView(router);
    send("completed_action", { operation, page, ...(view ? { view } : {}) });
  });
}
