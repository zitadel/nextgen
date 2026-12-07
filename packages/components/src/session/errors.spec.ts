import { ApiError } from "@zitadel/api/runtime/fetch";
import { describe, expect, it } from "vitest";

import { SESSION_FAILURE_MESSAGE, describeSessionFailure, isNoSession } from "./errors.js";

/**
 * Builds the rejection a session request gives for an error answer.
 *
 * @param status - The HTTP status.
 * @param code - The server's error code, when it sent one.
 * @returns The rejection.
 */
function answer(status: number, code?: string): ApiError {
  return new ApiError(
    status,
    "https://api.test.invalid/sessions/me",
    code ? { code } : null,
    "failed",
  );
}

describe("isNoSession", () => {
  it.each([
    [401, "auth.unauthorized"],
    [404, "sess.not_found"],
  ])("accepts the backend's own %i answer", (status, code) => {
    expect(isNoSession(answer(status, code))).toBe(true);
  });

  it.each([
    ["a 401 without the backend's code", answer(401)],
    ["a 404 without the backend's code", answer(404)],
    ["a 500", answer(500, "auth.unauthorized")],
    ["a 401 with another code", answer(401, "sess.not_found")],
    ["a network failure", new TypeError("fetch failed")],
    ["a value that is no error", "nope"],
  ])("rejects %s", (_label, error) => {
    expect(isNoSession(error)).toBe(false);
  });
});

describe("describeSessionFailure", () => {
  it("carries the status and the code of a server error", () => {
    expect(describeSessionFailure(answer(503, "srv.down"), "load")).toEqual({
      status: 503,
      code: "srv.down",
      message: SESSION_FAILURE_MESSAGE.load,
      phase: "load",
    });
  });

  it("carries the message and phase alone for any other failure", () => {
    expect(describeSessionFailure(new TypeError("fetch failed"), "signout")).toEqual({
      message: SESSION_FAILURE_MESSAGE.signout,
      phase: "signout",
    });
  });
});
