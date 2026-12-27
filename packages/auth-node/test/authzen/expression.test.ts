import { readFileSync } from "node:fs";
import { coazQuestions, fillCoaz } from "../../src/policy/coaz.ts";
import { create } from "../../src/policy/policy.ts";
import { celSubset } from "../../src/authzen/expression.ts";

const input = { token: { sub: "u" }, params: { arguments: { id: "7", list: [1] } } };

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;
const evaluation = {
  action: { name: "refund" },
  resource: { type: "invoice", id: "$params.arguments.id" },
  context: { agent: "$token.?client_id" },
};
const file = vectors<{
  token: unknown;
  params: unknown;
  expressions: { expression: string; value?: unknown; absent?: boolean }[];
  refused: string[];
}>("coaz");
const run = (expression: string) =>
  celSubset.evaluate(expression, { token: file.token, params: file.params });

describe("CELSubset", () => {
  it.each([
    ["$token.sub", "u"],
    ["$params.arguments.id", "7"],
    ["literal", "literal"],
    ["$$x", "$x"],
  ])("fills %s", (expression, value) => {
    expect(celSubset.evaluate(expression, input)).toEqual({ present: true, value });
  });

  it("leaves a missing optional key out", () => {
    expect(celSubset.evaluate("$token.?client_id", input).present).toBe(false);
  });

  it.each([
    "$token.missing",
    "$token.constructor",
    "$other.x",
    "$token.sub + 'x'",
    "$params.arguments.list[0]",
  ])("refuses %s", (expression) => {
    expect(() => celSubset.evaluate(expression, input)).toThrow("config_invalid (expression)");
  });

  it("builds the meta key and fills the question", () => {
    expect(create({ coaz: [evaluation] })).toHaveProperty(["net.openid.authzen/coaz-mcp"]);
    expect(fillCoaz(evaluation, input)).toEqual({
      subject: { type: "identity", id: "u" },
      action: "refund",
      resource: { type: "invoice", id: "7" },
      context: {},
    });
  });

  it.each([
    { subject: { type: "identity", id: "someone" } },
    { resource: { type: "x", id: "$a.b" } },
    { for_each: "x" },
  ])("refuses the mapping %j", (change) => {
    expect(() => create({ coaz: [{ ...evaluation, ...change } as never] })).toThrow(
      "config_invalid (coaz)",
    );
  });

  it.each(file.expressions)("$expression", ({ expression, value, absent }) => {
    const found = run(`$${expression}`);
    expect(found.present).toBe(!absent);
    expect(absent ? undefined : found.value).toEqual(value);
  });

  it.each(file.refused)("refuses %s", (expression) => {
    expect(() => run(`$${expression}`)).toThrow();
  });

  it("refuses a subject inside one of the evaluations", () => {
    expect(() =>
      coazQuestions({
        evaluations: [{ subject: { type: "group", id: "$token.sub" } }],
        action: { name: "a" },
        resource: { type: "t", id: "1" },
      }),
    ).toThrow("config_invalid (coaz)");
  });
});
