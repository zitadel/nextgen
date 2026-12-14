import { describe, expect, it } from "vitest";

import { errorSites, errorsSource } from "./errors";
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
      { code: "a.one", statuses: [404] },
      { code: "a.two", statuses: [404] },
      { code: "proj.not_found", statuses: [404] },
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

    expect(errorSites(document)).toEqual([{ code: "x.listed", statuses: [409] }]);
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

  it.each([
    ["400", "404", [400, 404]],
    ["500", "400", [400, 500]],
  ])("collects both statuses of a code answered under %s and %s", (first, second, statuses) => {
    const document = {
      paths: {
        "/p": {
          get: {
            responses: {
              [first]: { "x-zitadel-error-codes": ["d.same"] },
              [second]: { "x-zitadel-error-codes": ["d.same"] },
            },
          },
        },
      },
    };

    expect(errorSites(document)).toEqual([{ code: "d.same", statuses }]);
  });

  it("finds each code the bundled spec answers with, under its status", async () => {
    expect(errorSites(await loadSpec())).toContainEqual({
      code: "proj.not_found",
      statuses: [404],
    });
  });

  it("finds the publish status beside the flow status in the bundled spec", async () => {
    expect(errorSites(await loadSpec())).toContainEqual({
      code: "idp.endpoints_partial",
      statuses: [400, 500],
    });
  });
});

describe("errorsSource", () => {
  it("makes a class of its status's class for each code", () => {
    const source = errorsSource([{ code: "proj.not_found", statuses: [404] }]);

    expect(source).toContain(
      'import { errorCodeClass, HttpNotFoundError } from "../runtime/api-error";',
    );
    expect(source).toContain(
      'export const ProjNotFoundError = /* @__PURE__ */ errorCodeClass(HttpNotFoundError, "proj.not_found");',
    );
  });

  it.each([
    [[400, 404], "HttpClientError"],
    [[500, 503], "HttpServerError"],
    [[400, 500], "ApiError"],
  ])("extends the class that statuses %j share: %s", (statuses, parent) => {
    const source = errorsSource([{ code: "d.same", statuses }]);

    expect(source).toContain(`errorCodeClass(${parent}, "d.same")`);
    expect(source).toContain(`import { errorCodeClass, ${parent} } from "../runtime/api-error";`);
    expect(source).toContain(`with ${statuses.join(" or ")}.`);
  });

  it("refuses a status that has no status class", () => {
    expect(() => errorsSource([{ code: "teapot.brewing", statuses: [418] }])).toThrow(/418/);
  });

  it.each([
    ["api", "ApiError"],
    ["1st.failure", "1stFailureError"],
    ["a b", "A bError"],
  ])("refuses the code %s, whose class %s cannot be declared", (code, name) => {
    expect(() => errorsSource([{ code, statuses: [404] }])).toThrow(name);
  });

  it("refuses two codes that make one class name", () => {
    expect(() =>
      errorsSource([
        { code: "proj.not_found", statuses: [404] },
        { code: "proj_not.found", statuses: [404] },
      ]),
    ).toThrow(/ProjNotFoundError/);
  });
});
