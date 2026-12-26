import { describe, expect, it } from "vitest";

import { DEFAULT_SETUP_USE_CASE, getDefaultHumanUserSchema, SETUP_USE_CASES } from "./defaults.js";
import { schemaConfigSchema } from "./schemas.js";

/** The field set each use case is contracted to collect. */
const EXPECTED_FIELDS: Record<string, string[]> = {
  minimal: ["email"],
  consumer: ["email", "givenName", "familyName"],
  business: ["email", "givenName", "familyName", "companyName"],
};

/** The fields each use case names its users by (`x-display`); none for minimal. */
const EXPECTED_DISPLAY: Record<string, string[] | undefined> = {
  minimal: undefined,
  consumer: ["givenName", "familyName"],
  business: ["givenName", "familyName"],
};

/**
 * Use-case hygiene: every use case must render a schema the server would
 * accept, which collects exactly the use case's fields (#448).
 */
describe.each([...SETUP_USE_CASES])("use case %s", (useCase) => {
  const expected = EXPECTED_FIELDS[useCase];

  it("renders a valid schema of the same user type, with a password and a passkey", () => {
    const schema = getDefaultHumanUserSchema({ useCase });

    expect(schemaConfigSchema.safeParse(schema).success).toBe(true);
    expect(schema).toMatchObject({
      objectType: "human-user",
      "x-auth-methods": { password: { enabled: true }, passkey: { enabled: true } },
    });
  });

  it("collects exactly its field set, with email the only required property", () => {
    const schema = getDefaultHumanUserSchema({ useCase }) as unknown as {
      properties: Record<string, unknown>;
      required: string[];
    };
    expect(Object.keys(schema.properties)).toEqual(expected);
    expect(schema.required).toEqual(["email"]);
  });

  it("names its users by the name fields it collects", () => {
    const schema = getDefaultHumanUserSchema({ useCase }) as { "x-display"?: string[] };
    expect(schema["x-display"]).toEqual(EXPECTED_DISPLAY[useCase]);
  });

  it("asks for its whole field set at sign-up, in order", () => {
    const schema = getDefaultHumanUserSchema({ useCase }) as { "x-sign-up"?: string[] };
    // Without the list a sign-up asks for the required ones: email.
    expect(schema["x-sign-up"] ?? ["email"]).toEqual(expected);
  });
});

describe("use-case selection", () => {
  it("defaults to minimal", () => {
    expect(DEFAULT_SETUP_USE_CASE).toBe("minimal");
    expect(getDefaultHumanUserSchema()).toEqual(getDefaultHumanUserSchema({ useCase: "minimal" }));
  });

  it("gives business a companyName property stored as a plain attribute", () => {
    const schema = getDefaultHumanUserSchema({ useCase: "business" }) as {
      properties: Record<string, Record<string, unknown>>;
    };
    expect(schema.properties.companyName).toMatchObject({ type: "string" });
    // companyName is not required and carries no identity/claim wiring yet.
    // (The line above asserts presence, so the assertion here is safe.)
    expect(schema.properties.companyName!["x-claim"]).toBeUndefined();
  });

  it("rejects an unknown use case naming the known ones", () => {
    expect(() => getDefaultHumanUserSchema({ useCase: "enterprise" })).toThrowError(
      /unknown setup use case "enterprise".*minimal.*consumer.*business/,
    );
  });

  it("rejects prototype-chain keys as unknown use cases", () => {
    for (const useCase of ["__proto__", "constructor", "toString"]) {
      expect(() => getDefaultHumanUserSchema({ useCase })).toThrowError(/unknown setup use case/);
    }
  });
});
