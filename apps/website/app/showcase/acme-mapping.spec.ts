import { describe, expect, it } from "vitest";

import {
  CREATE_REFUSED,
  claimMapping,
  firstSignIn,
  labelOf,
  type MappingState,
  mappingRefusal,
  RECORDED,
} from "./acme-mapping";

// Each case is a sign-in the recording made (showcase/runs.ts), with what
// Acme ID sent, as its log has it, and what the server did.
const withSent = (sent: MappingState["sent"]): MappingState => ({ ...RECORDED, sent });

describe("firstSignIn", () => {
  it("creates Riley with no form, as `user get` printed her", () => {
    const outcome = firstSignIn(RECORDED);
    expect(outcome).toEqual({
      kind: "created",
      attributes: {
        givenName: "Riley",
        department: "Finance",
        email: "riley.chen@acme.example",
        familyName: "Chen",
      },
    });
    // The order `user get --json` printed them in.
    expect(outcome.kind === "created" && Object.keys(outcome.attributes)).toEqual([
      "givenName",
      "department",
      "email",
      "familyName",
    ]);
  });

  it("asks Jordan for the email Acme ID didn't send, and fills the rest", () => {
    const outcome = firstSignIn(
      withSent({
        sub: "acme-2b81d044",
        given_name: "Jordan",
        family_name: "Patel",
        department: "Sales",
      }),
    );
    expect(outcome).toEqual({
      kind: "form",
      asks: [{ property: "email", prefilled: undefined, unverified: false }],
      attributes: { givenName: "Jordan", department: "Sales", familyName: "Patel" },
    });
  });

  it("asks Morgan to confirm an email Acme ID didn't verify, prefilled", () => {
    const outcome = firstSignIn(
      withSent({
        sub: "acme-5d0e7712",
        email: "morgan.lee@acme.example",
        email_verified: false,
        given_name: "Morgan",
        family_name: "Lee",
        department: "Legal",
      }),
    );
    expect(outcome).toEqual({
      kind: "form",
      asks: [{ property: "email", prefilled: "morgan.lee@acme.example", unverified: true }],
      attributes: { givenName: "Morgan", department: "Legal", familyName: "Lee" },
    });
  });

  it("refuses Casey's verified email that isn't an address", () => {
    const outcome = firstSignIn(
      withSent({
        sub: "acme-91c4e6b0",
        email: "casey",
        email_verified: true,
        given_name: "Casey",
        family_name: "Ng",
        department: "Support",
      }),
    );
    expect(outcome).toEqual({ kind: "refused", at: "sign-in", lines: [CREATE_REFUSED] });
  });

  it("asks Avery to confirm an unverified email before checking its format", () => {
    const outcome = firstSignIn(
      withSent({
        sub: "acme-0a77d3f5",
        email: "casey",
        email_verified: false,
        given_name: "Avery",
        family_name: "Ng",
        department: "Support",
      }),
    );
    expect(outcome.kind === "form" && outcome.asks).toEqual([
      { property: "email", prefilled: "casey", unverified: true },
    ]);
  });

  it("stops at the dry run when the department is mapped but not in the schema", () => {
    const outcome = firstSignIn({
      ...RECORDED,
      inSchema: { ...RECORDED.inSchema, department: false },
    });
    expect(outcome).toEqual({ kind: "refused", at: "deploy", lines: mappingRefusal("department") });
    expect(mappingRefusal("department")[1]).toBe(
      '  - .zitadel/idps/acme-id.json: claim_mapping target "department" is not a property of any schema that lists "acme-id" in sso.providers. Fix the name, or remove the row. (E_VALIDATION)',
    );
  });

  it("leaves out a property whose claim isn't sent, and fills one from the claim it is remapped to", () => {
    const outcome = firstSignIn({
      ...RECORDED,
      sent: { ...RECORDED.sent, given_name: undefined },
      mapping: { ...RECORDED.mapping, department: "family_name" },
    });
    expect(outcome).toEqual({
      kind: "created",
      attributes: { department: "Chen", email: "riley.chen@acme.example", familyName: "Chen" },
    });
  });

  it("drops a property out of the schema when nothing maps to it", () => {
    const outcome = firstSignIn({
      ...RECORDED,
      mapping: { ...RECORDED.mapping, department: undefined },
      inSchema: { ...RECORDED.inSchema, department: false },
    });
    expect(outcome.kind).toBe("created");
  });
});

describe("claimMapping", () => {
  it("writes the recorded connection file's rows, in key order", () => {
    expect(claimMapping(RECORDED.mapping)).toEqual({
      department: "department",
      email: "email",
      familyName: "family_name",
      givenName: "given_name",
    });
    expect(Object.keys(claimMapping({ givenName: "given_name", email: "email" }))).toEqual([
      "email",
      "givenName",
    ]);
  });
});

describe("labelOf", () => {
  it("makes a property's name readable", () => {
    expect(labelOf("familyName")).toBe("Family name");
    expect(labelOf("email")).toBe("Email");
  });
});
