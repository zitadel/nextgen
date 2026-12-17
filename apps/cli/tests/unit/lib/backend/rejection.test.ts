import { describe, expect, it } from "vitest";

import { describeRejection } from "@/lib/backend/rejection";

describe("describeRejection", () => {
  it.each([
    ["a body that names nothing", { code: "req.invalid" }, ""],
    [
      "one field",
      { details: { fields: ["protocol"] } },
      "The server rejected this field: protocol.",
    ],
    [
      "several fields, nested",
      { details: { details: { fields: ["protocol", "issuer"] } } },
      "The server rejected these fields: protocol, issuer.",
    ],
    [
      "a missing endpoint",
      { details: { missing: ["token_endpoint"] } },
      "The server reports this endpoint missing: token_endpoint.",
    ],
    [
      "a refused resource",
      { details: { resources: [{ kind: "flow", handle: "login", message: "has no entry" }] } },
      "flow login: has no entry.",
    ],
  ])("describes %s", (_body, body, expected) => {
    expect(describeRejection(body)).toBe(expected);
  });
});
