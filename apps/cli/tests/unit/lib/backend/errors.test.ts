import { describe, expect, it } from "vitest";

import {
  BackendError,
  ConflictError,
  ForbiddenError,
  InvalidError,
  NotFoundError,
  UnauthorizedError,
  UnavailableError,
} from "@/lib/backend/errors";
import { ZitadelLibError } from "@/lib/lib-error";

const URL_ = "http://localhost:8080/widgets";

describe("BackendError", () => {
  it.each([
    ["a not-found class", new NotFoundError("m"), "E_NOT_FOUND"],
    ["a conflict class", new ConflictError("m"), "E_CONFLICT"],
    ["an unauthorized class", new UnauthorizedError("m"), "E_AUTH"],
    ["a forbidden class", new ForbiddenError("m"), "E_AUTH"],
    [
      "an unavailable class with a reason why",
      new UnavailableError("m", { why: "timeout" }),
      "E_NETWORK",
    ],
    ["an invalid class", new InvalidError("m"), "E_VALIDATION"],
    ["a plain backend error with no status or url", new BackendError("m"), "E_VALIDATION"],
    ["a 401 answer", new BackendError("m", { status: 401, url: URL_ }), "E_AUTH"],
    ["a 403 answer", new BackendError("m", { status: 403, url: URL_ }), "E_AUTH"],
    ["a 404 answer", new BackendError("m", { status: 404, url: URL_ }), "E_NOT_FOUND"],
    ["a 409 answer", new BackendError("m", { status: 409, url: URL_ }), "E_CONFLICT"],
    ["a 410 answer", new BackendError("m", { status: 410, url: URL_ }), "E_NOT_FOUND"],
    ["a 429 answer", new BackendError("m", { status: 429, url: URL_ }), "E_NETWORK"],
    ["a 500 answer", new BackendError("m", { status: 500, url: URL_ }), "E_NETWORK"],
    ["a 400 answer", new BackendError("m", { status: 400, url: URL_ }), "E_VALIDATION"],
  ] as const)("gives %s the code %s", (_label, error, code) => {
    expect(error.code).toBe(code);
  });

  it.each([
    [
      "a refusal of its own accord wins",
      new BackendError("m", {
        refused: "backend-user-unnamed",
        status: 404,
        url: URL_,
        body: { code: "req.not_found" },
      }),
      "backend-user-unnamed",
    ],
    [
      "an unavailable request that was unreachable",
      new UnavailableError("m", { why: "unreachable" }),
      "backend-unreachable",
    ],
    [
      "an unavailable request that timed out",
      new UnavailableError("m", { why: "timeout" }),
      "backend-timeout",
    ],
    [
      "an unavailable request that was unreadable",
      new UnavailableError("m", { why: "unreadable" }),
      "backend-unreadable",
    ],
    [
      "a 404 whose body is the unknown-path envelope",
      new BackendError("m", { status: 404, url: URL_, body: { code: "req.not_found" } }),
      "backend-endpoint-missing",
    ],
    [
      "a 404 from a hostname that serves only a project's login",
      new BackendError("m", { status: 404, url: URL_, body: { code: "req.wrong_host" } }),
      "backend-wrong-host",
    ],
    [
      "a 404 with any other body",
      new BackendError("m", { status: 404, url: URL_, body: { code: "schema.notfound" } }),
      "backend-failed",
    ],
    [
      "an answer with a body the server refused",
      new BackendError("m", { status: 400, url: URL_, body: { code: "dep.invalid" } }),
      "backend-rejected",
    ],
    ["a failure with nothing to say", new BackendError("m"), "backend-failed"],
  ] as const)("gives %s the reason %s", (_label, error, reason) => {
    expect(error.reason).toBe(reason);
  });

  it.each([
    ["an object of facts", { near: ["users"] }, { near: ["users"] }],
    ["nothing", undefined, {}],
    ["null", null, {}],
    ["a string", "facts", {}],
    ["a number", 5, {}],
    ["an array", ["users"], {}],
  ] as const)("reports %s as the details %j", (_label, facts, details) => {
    expect(new BackendError("m", { details: facts }).details).toEqual(details);
  });

  it("is a ZitadelLibError", () => {
    expect(new BackendError("m")).toBeInstanceOf(ZitadelLibError);
  });
});
