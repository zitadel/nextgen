import { describe, expect, it } from "vitest";

import {
  ApiError,
  HttpBadRequestError,
  HttpClientError,
  HttpNotFoundError,
  HttpServerError,
  HttpServiceUnavailableError,
  errorClassName,
  errorCodeClass,
  statusErrors,
} from "./api-error";

describe("ApiError", () => {
  it("is named ApiError and is not a status family", () => {
    const error = new ApiError(418, "http://x/p", undefined, "m");

    expect(error.name).toBe("ApiError");
    expect(error).not.toBeInstanceOf(HttpClientError);
  });
});

describe("status families", () => {
  it("makes a 4xx status a client error", () => {
    expect(new HttpBadRequestError(400, "u", undefined, "m")).toBeInstanceOf(HttpClientError);
  });

  it("makes a 5xx status a server error", () => {
    expect(new HttpServiceUnavailableError(503, "u", undefined, "m")).toBeInstanceOf(
      HttpServerError,
    );
  });

  it("keeps a server error out of the client family", () => {
    expect(new HttpServiceUnavailableError(503, "u", undefined, "m")).not.toBeInstanceOf(
      HttpClientError,
    );
  });
});

describe("status classes", () => {
  it("names each class after itself", () => {
    expect(new HttpNotFoundError(404, "u", undefined, "m").name).toBe("HttpNotFoundError");
  });

  it("gives each class the status it is for", () => {
    expect(HttpNotFoundError.status).toBe(404);
  });

  it("builds every class in statusErrors with the status it is keyed by", () => {
    for (const [status, Class] of Object.entries(statusErrors)) {
      if (Class === undefined) {
        throw new Error(`statusErrors has no class under ${status}`);
      }
      expect(new Class(Number(status), "u", undefined, "m").status).toBe(Number(status));
    }
  });
});

describe("errorClassName", () => {
  it.each([
    ["proj.not_found", "ProjNotFoundError"],
    ["claim_challenge.not_found", "ClaimChallengeNotFoundError"],
    ["internal", "InternalError"],
    ["proj.claim-expired", "ProjClaimExpiredError"],
  ])("makes %s the class %s", (code, name) => {
    expect(errorClassName(code)).toBe(name);
  });
});

describe("errorCodeClass", () => {
  const ProjNotFound = errorCodeClass(HttpNotFoundError, "proj.not_found");

  it("matches an error built from the class without a body", () => {
    expect(new ProjNotFound(404, "u", undefined, "m")).toBeInstanceOf(ProjNotFound);
  });

  it("gives an error built from the class its code", () => {
    expect(new ProjNotFound(404, "u", undefined, "m").code).toBe("proj.not_found");
  });

  it("names the class after the code", () => {
    expect(ProjNotFound.name).toBe("ProjNotFoundError");
  });

  it("keeps another error with the code out of a subclass", () => {
    class Mine extends ProjNotFound {}

    expect(new ProjNotFound(404, "u", undefined, "m")).not.toBeInstanceOf(Mine);
  });
});
