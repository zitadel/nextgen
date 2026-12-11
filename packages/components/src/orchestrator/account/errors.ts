import { ApiError } from "@zitadel/api/runtime/fetch";

/**
 * The error-specific context of a refusal, which the server nests as `details.details`.
 *
 * @param error - What the request rejected with.
 * @returns The context, or an empty object when the server sent none.
 */
export function errorDetails(error: unknown): Readonly<Record<string, unknown>> {
  if (!(error instanceof ApiError)) {
    return {};
  }
  const body = error.body as { details?: { details?: unknown } } | null | undefined;
  const details = body?.details?.details;
  return typeof details === "object" && details !== null
    ? (details as Record<string, unknown>)
    : {};
}
