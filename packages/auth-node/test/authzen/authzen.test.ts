import { readFileSync } from "node:fs";
import { celSubset, coaz, fillCoaz, ZitadelAuthZenDecider } from "../../src/authzen/authzen.ts";
import { createServices } from "../../src/port/port.ts";

const input = { token: { sub: "u" }, params: { arguments: { id: "7", list: [1] } } };
const question = {
  subject: { type: "identity", id: "u:1" },
  action: "read",
  resource: { type: "doc", id: "1" },
  context: {},
};

function setup(answer: unknown, options = {}) {
  const fetch = vi.fn<typeof globalThis.fetch>(async () => Response.json(answer));
  const decider = new ZitadelAuthZenDecider(
    { issuer: "https://a.example", services: createServices({ fetch }) },
    { endpoint: "https://pdp.example", ...options },
  );
  const body = () => JSON.parse(String(fetch.mock.calls[0]?.[1]?.body)) as Record<string, unknown>;
  return { decider, fetch, body };
}

describe("celSubset", () => {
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
});

describe("coaz and fillCoaz", () => {
  const evaluation = {
    action: { name: "refund" },
    resource: { type: "invoice", id: "$params.arguments.id" },
    context: { agent: "$token.?client_id" },
  };

  it("builds the meta key and fills the question", () => {
    expect(coaz({ evaluation })).toHaveProperty(["net.openid.authzen/coaz-mcp"]);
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
    expect(() => coaz({ evaluation: { ...evaluation, ...change } as never })).toThrow(
      "config_invalid (coaz)",
    );
  });
});

describe("ZitadelAuthZenDecider", () => {
  it("asks one question and reads the decision", async () => {
    const { decider, fetch } = setup({ decision: true });
    await expect(decider.evaluate([question])).resolves.toEqual([{ allowed: true }]);
    expect(String(fetch.mock.calls[0]?.[0])).toBe("https://pdp.example/access/v1/evaluation");
  });

  it("encodes IDs for OpenFGA", async () => {
    const { decider, body } = setup({ decision: false }, { idEncoding: "openfga" });
    await decider.evaluate([question]);
    expect(body().subject).toEqual({ type: "identity", id: "u%3A1" });
  });

  it("denies anything but true", async () => {
    const { decider } = setup({ evaluations: [{ decision: "true" }, { decision: true }] });
    const answers = await decider.evaluate([question, question]);
    expect(answers.map((one) => one.allowed)).toEqual([false, true]);
  });

  it.each([{ evaluations: [] }, "x"])("fails on the answer %j", async (answer) => {
    const { decider } = setup(answer);
    await expect(decider.evaluate([question, question])).rejects.toThrow();
  });

  it("limits the number of questions and requires https", async () => {
    const { decider } = setup({}, { maxEvaluations: 1 });
    await expect(decider.evaluate([question, question])).rejects.toMatchObject({
      code: "config_invalid",
    });
    expect(() => setup({}, { endpoint: "http://pdp.example" })).toThrow(
      "config_invalid (endpoint)",
    );
  });

  const endpoint = "https://pdp.example/v1/one";

  function discovery(issuer: string, document: Record<string, unknown>) {
    const fetch = vi.fn<typeof globalThis.fetch>(async (url) =>
      String(url).includes("authzen-configuration")
        ? Response.json(document)
        : Response.json({ decision: true }),
    );
    const decider = new ZitadelAuthZenDecider({ issuer, services: createServices({ fetch }) });
    const asked = () => fetch.mock.calls.map(([url]) => String(url));
    return { decider, asked };
  }

  it.each([
    ["https://a.example", "https://a.example/.well-known/authzen-configuration"],
    ["https://a.example/", "https://a.example/.well-known/authzen-configuration"],
    ["https://a.example/tenant1", "https://a.example/.well-known/authzen-configuration/tenant1"],
    ["https://a.example/tenant1/", "https://a.example/.well-known/authzen-configuration/tenant1"],
  ])("finds the endpoints of %s", async (issuer, address) => {
    const { decider, asked } = discovery(issuer, {
      policy_decision_point: issuer,
      access_evaluation_endpoint: endpoint,
    });
    expect(asked()).toEqual([]);
    await decider.evaluate([question]);
    await decider.evaluate([question, question]);
    // The document is read once. Without a plural endpoint, each question goes alone.
    expect(asked()).toEqual([address, endpoint, endpoint, endpoint]);
  });

  it.each([
    { policy_decision_point: "https://other.example", access_evaluation_endpoint: endpoint },
    { policy_decision_point: "https://a.example" },
    {
      policy_decision_point: "https://a.example",
      access_evaluation_endpoint: "http://pdp.example",
    },
  ])("refuses the metadata %j", async (document) => {
    const { decider, asked } = discovery("https://a.example", document);
    await expect(decider.evaluate([question])).rejects.toMatchObject({ code: "config_invalid" });
    expect(asked()).toHaveLength(1);
  });
});

describe("ZitadelAuthZenDecider with several questions", () => {
  const two = [question, { ...question, action: "write" }];

  it("takes a short answer that ends with a no, only for MCP calls", async () => {
    const answer = { evaluations: [{ decision: false }] };
    const { decider, body } = setup(answer);
    await expect(decider.evaluate(two)).resolves.toEqual([{ allowed: false }, { allowed: false }]);
    expect(body().options).toEqual({ evaluations_semantic: "deny_on_first_deny" });
  });

  // OpenFGA answers only the questions up to the first no.
  it("reads a yes and then a no as a refusal of the rest", async () => {
    const { decider } = setup({ evaluations: [{ decision: true }, { decision: false }] });
    await expect(decider.evaluate([...two, question])).resolves.toEqual([
      { allowed: true },
      { allowed: false },
      { allowed: false },
    ]);
  });

  it("asks one by one where the server has no plural address", async () => {
    const { decider, fetch } = setup({});
    fetch
      .mockResolvedValueOnce(new Response(null, { status: 404 }))
      .mockResolvedValueOnce(Response.json({ decision: true }))
      .mockResolvedValueOnce(Response.json({ decision: true }));
    await expect(decider.evaluate(two)).resolves.toEqual([{ allowed: true }, { allowed: true }]);
    expect(fetch).toHaveBeenCalledTimes(3);
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared expression vectors", () => {
  const file = vectors<{
    token: unknown;
    params: unknown;
    expressions: { expression: string; value?: unknown; absent?: boolean }[];
    refused: string[];
  }>("coaz");
  const run = (expression: string) =>
    celSubset.evaluate(expression, { token: file.token, params: file.params });

  it.each(file.expressions)("$expression", ({ expression, value, absent }) => {
    const found = run(`$${expression}`);
    expect(found.present).toBe(!absent);
    expect(absent ? undefined : found.value).toEqual(value);
  });

  it.each(file.refused)("refuses %s", (expression) => {
    expect(() => run(`$${expression}`)).toThrow();
  });
});
