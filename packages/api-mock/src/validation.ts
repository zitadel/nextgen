/**
 * Request and response validation shared by the mock's MSW handlers: the error envelope, the body
 * and query readers, the generated-zod checks that refuse a request or breach a response, and the
 * page cursor of the list operations.
 *
 * It has no Node-only imports, so the sign-in handlers that the browser bundle includes can use it.
 */
import { HttpResponse } from "msw";
import type { z } from "zod";

/**
 * Spec-defined error envelope. Matches `api/openapi/components/error-details.yaml`
 * and the structural shape of every per-endpoint `*Default`/`*4xx` error type
 * orval emits.
 */
export type ErrorBody = {
  code: string;
  message: string;
  details?: Record<string, unknown>;
};

export function errorBody(
  code: string,
  message: string,
  details?: Record<string, unknown>,
): ErrorBody {
  return details === undefined ? { code, message } : { code, message, details };
}

export async function readJson(request: Request): Promise<Record<string, unknown> | null> {
  try {
    const parsed = (await request.json()) as unknown;
    if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
      return null;
    }
    return parsed as Record<string, unknown>;
  } catch {
    return null;
  }
}

export const INVALID_JSON = errorBody("req.invalid", "request body must be valid JSON");

/**
 * Run `safeParse` against the generated Zod and return either the
 * parsed (and defaulted) value or a 400 `req.invalid` `HttpResponse`
 * carrying the Zod issue list, as the server answers a request that fails
 * base validation. The discriminant key (`ok`) lets the caller short-
 * circuit cleanly. Used uniformly for path params, query params and
 * request bodies.
 */
export function parse<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
): { ok: true; data: z.output<S> } | { ok: false; response: HttpResponse<ErrorBody> } {
  return check(schema, value, 400, "req.invalid", "request does not conform to spec");
}

/**
 * `parse` for a response on its way out: a body the mock builds that breaks
 * the spec is the mock's own fault, so it answers `500 internal`.
 */
export function parseOut<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
): { ok: true; data: z.output<S> } | { ok: false; response: HttpResponse<ErrorBody> } {
  return check(schema, value, 500, "internal", "mock response does not conform to spec");
}

function check<S extends z.ZodTypeAny>(
  schema: S,
  value: unknown,
  status: number,
  code: string,
  message: string,
): { ok: true; data: z.output<S> } | { ok: false; response: HttpResponse<ErrorBody> } {
  const result = schema.safeParse(value);
  if (result.success) {
    return { ok: true, data: result.data };
  }
  return {
    ok: false,
    response: HttpResponse.json(errorBody(code, message, { issues: result.error.issues }), {
      status,
    }),
  };
}

export function queryRecord(request: Request): Record<string, string> {
  return Object.fromEntries(new URL(request.url).searchParams);
}

/**
 * A `GET` list's query record with `limit` as a number: URLs carry strings and
 * the generated zod does not coerce, so an out-of-range limit is refused by the
 * schema rather than silently normalised.
 */
export function listQueryRecord(request: Request): Record<string, unknown> {
  const { limit, ...rest } = queryRecord(request);
  return { ...rest, ...(limit === undefined ? {} : { limit: Number(limit) }) };
}

/**
 * One page of a `GET` list. The real cursor is opaque; the mock's is the next
 * start index, and a token it never minted is refused with `req.invalid`, like
 * the real server.
 */
export function pageOf<T>(
  records: readonly T[],
  limit: number,
  pageToken: string | undefined,
):
  | { ok: true; page: T[]; next: string | undefined }
  | { ok: false; response: HttpResponse<ErrorBody> } {
  const start = pageToken === undefined ? 0 : Number(pageToken);
  if (!Number.isInteger(start) || start < 0) {
    return {
      ok: false,
      response: HttpResponse.json(errorBody("req.invalid", "invalid page token"), { status: 400 }),
    };
  }
  const page = records.slice(start, start + limit);
  return {
    ok: true,
    page,
    next: start + limit < records.length ? String(start + limit) : undefined,
  };
}

/**
 * Whether a value is a plain object, the shape a body or a patch must have.
 *
 * @param value - The value to test.
 * @returns `true` for a non-null, non-array object.
 */
export function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
