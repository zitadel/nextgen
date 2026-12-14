import { describe, expect, it } from "vitest";

import { errorClassName, errorSites, errorsSource } from "./errors";
import { loadSpec } from "./spec";

/** An operation whose `404` response answers with the given content schema. */
function notFound(schema: unknown) {
  return {
    paths: {
      "/p": {
        get: {
          responses: {
            "404": { content: { "application/json": { schema } } },
          },
        },
      },
    },
  };
}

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

describe("errorSites", () => {
  it("finds a code in a response's schema, its oneOf, anyOf and allOf branches, once, sorted", () => {
    const document = {
      paths: {
        "/p": {
          get: {
            responses: {
              "200": {
                content: {
                  "application/json": { schema: { properties: { code: { const: "ok.fine" } } } },
                },
              },
              "404": {
                content: {
                  "application/json": {
                    schema: {
                      oneOf: [
                        { properties: { code: { const: "proj.not_found" } } },
                        { anyOf: [{ properties: { code: { const: "proj.not_found" } } }] },
                        { allOf: [{ properties: { code: { enum: ["a.one", "a.two"] } } }] },
                      ],
                    },
                  },
                },
              },
              default: {
                content: {
                  "application/json": {
                    schema: { properties: { code: { const: "never.named" } } },
                  },
                },
              },
            },
          },
        },
      },
    };

    expect(errorSites(document)).toEqual([
      { code: "a.one", status: 404 },
      { code: "a.two", status: 404 },
      { code: "proj.not_found", status: 404 },
    ]);
  });

  it("finds a code the response lists in x-zitadel-error-codes", () => {
    const document = {
      paths: {
        "/p": {
          post: {
            responses: { "409": { "x-zitadel-error-codes": ["x.listed"] } },
          },
        },
      },
    };

    expect(errorSites(document)).toEqual([{ code: "x.listed", status: 409 }]);
  });

  it("does not follow a code property nested below the body's top level", () => {
    const schema = { properties: { error: { properties: { code: { const: "nested.no" } } } } };

    expect(errorSites(notFound(schema))).toEqual([]);
  });

  it("refuses x-zitadel-error-codes that is not an array of strings", () => {
    const document = {
      paths: { "/p": { get: { responses: { "400": { "x-zitadel-error-codes": "x.one" } } } } },
    };

    expect(() => errorSites(document)).toThrow(/x-zitadel-error-codes/);
  });

  it("refuses a code answered under two statuses", () => {
    const document = {
      paths: {
        "/p": {
          get: {
            responses: {
              "400": { "x-zitadel-error-codes": ["d.same"] },
              "404": { "x-zitadel-error-codes": ["d.same"] },
            },
          },
        },
      },
    };

    expect(() => errorSites(document)).toThrow(/d\.same/);
  });

  it("finds each code the bundled spec answers with, under its status", async () => {
    expect(errorSites(await loadSpec())).toContainEqual({ code: "proj.not_found", status: 404 });
  });
});

describe("errorsSource", () => {
  it("makes a class extending its status's class, and a lookup entry for it", () => {
    const source = errorsSource([{ code: "proj.not_found", status: 404 }]);

    expect(source).toContain('import { HttpNotFoundError } from "../runtime/api-error";');
    expect(source).toContain("export class ProjNotFoundError extends HttpNotFoundError {");
    expect(source).toContain('"proj.not_found": ProjNotFoundError,');
  });

  it("refuses a status that has no status class", () => {
    expect(() => errorsSource([{ code: "teapot.brewing", status: 418 }])).toThrow(/418/);
  });

  it.each([
    ["api", "ApiError"],
    ["1st.failure", "1stFailureError"],
    ["a b", "A bError"],
  ])("refuses the code %s, whose class %s cannot be declared", (code, name) => {
    expect(() => errorsSource([{ code, status: 404 }])).toThrow(name);
  });

  it("refuses two codes that make one class name", () => {
    expect(() =>
      errorsSource([
        { code: "proj.not_found", status: 404 },
        { code: "proj_not.found", status: 404 },
      ]),
    ).toThrow(/ProjNotFoundError/);
  });
});
