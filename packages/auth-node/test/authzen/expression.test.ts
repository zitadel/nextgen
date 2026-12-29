import { coazQuestions, fillCoaz } from "../../src/policy/coaz.ts";
import { create } from "../../src/policy/policy.ts";
import { ZitadelCelSubset } from "../../src/authzen/expression.ts";

const input = { token: { sub: "u" }, params: { arguments: { id: "7", list: [1] } } };

const evaluation = {
  action: { name: "refund" },
  resource: { type: "invoice", id: "$params.arguments.id" },
  context: { agent: "$token.?client_id" },
};
const file = {
  token: {
    sub: "ada",
    aud: ["x"],
  },
  params: {
    name: "refund",
    arguments: {
      invoiceId: "7",
      amount: 2,
    },
  },
  expressions: [
    {
      expression: "token.sub",
      value: "ada",
    },
    {
      expression: "params.arguments.invoiceId",
      value: "7",
    },
    {
      expression: "params.arguments.amount",
      value: 2,
    },
    {
      expression: "params.name",
      value: "refund",
    },
    {
      expression: "'text'",
      value: "text",
    },
    {
      expression: "12",
      value: 12,
    },
    {
      expression: "true",
      value: true,
    },
    {
      expression: "token.?client_id",
      absent: true,
    },
  ],
  refused: [
    "token.client_id",
    "size(token.sub)",
    "token.sub + 'a'",
    "other.x",
    "token",
    "params.arguments.invoiceId.more",
  ],
  mapping: {
    "net.openid.authzen/coaz-mcp": {
      evaluation: {
        subject: {
          type: "identity",
          id: "$token.sub",
        },
        action: {
          name: "can_refund",
        },
        resource: {
          type: "invoice",
          id: "$params.arguments.invoiceId",
        },
        context: {
          agent: "$token.?nothing",
          amount: "$params.arguments.amount",
          literal: "$$5",
        },
      },
    },
  },
  evaluation: {
    subject: {
      type: "identity",
      id: "ada",
    },
    action: {
      name: "can_refund",
    },
    resource: {
      type: "invoice",
      id: "7",
    },
    context: {
      amount: 2,
      literal: "$5",
    },
  },
} as {
  token: unknown;
  params: unknown;
  expressions: { expression: string; value?: unknown; absent?: boolean }[];
  refused: string[];
};
const run = (expression: string) =>
  ZitadelCelSubset.evaluate(expression, { token: file.token, params: file.params });

describe("CELSubset", () => {
  it.each([
    ["$token.sub", "u"],
    ["$params.arguments.id", "7"],
    ["literal", "literal"],
    ["$$x", "$x"],
  ])("fills %s", (expression, value) => {
    expect(ZitadelCelSubset.evaluate(expression, input)).toEqual({ present: true, value });
  });

  it("leaves a missing optional key out", () => {
    expect(ZitadelCelSubset.evaluate("$token.?client_id", input).present).toBe(false);
  });

  it.each([
    "$token.missing",
    "$token.constructor",
    "$other.x",
    "$token.sub + 'x'",
    "$params.arguments.list[0]",
  ])("refuses %s", (expression) => {
    expect(() => ZitadelCelSubset.evaluate(expression, input)).toThrow(
      "config_invalid (expression)",
    );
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
