import { describe, expect, it } from "vitest";
import { aSchemaListing } from "@tests/helpers/schemas";
import { ACME, agreeing, issuesOf, SCHEMA_FILE, SCHEMA_PATH } from "@tests/helpers/sso-rules";

describe("sso/duplicate-provider", () => {
  it("refuses a schema that lists a provider more than once, reporting it once", () => {
    const documents = agreeing(ACME, {
      schemas: { [SCHEMA_FILE]: aSchemaListing(["acme", "acme", "acme"]) },
    });

    const issues = issuesOf("sso/duplicate-provider", documents);

    expect(issues).toEqual([
      {
        severity: "error",
        rule: "sso/duplicate-provider",
        file: SCHEMA_PATH,
        slug: "acme",
        message: 'sso.providers lists "acme" more than once. List each provider once.',
      },
    ]);
  });

  it("stays silent on a schema that lists each provider once", () => {
    const issues = issuesOf("sso/duplicate-provider", agreeing(ACME));

    expect(issues).toEqual([]);
  });
});
