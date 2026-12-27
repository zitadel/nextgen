import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelDPoPSender } from "../../src/proof/dpop.ts";
import { fakeSigner } from "../../src/testkit/fakes.ts";
import { ZitadelAuthZenDecider } from "../../src/authzen/authzen.ts";
import { ZitadelPrincipal } from "../../src/dialect/dialect.ts";
import { ZitadelAction } from "../../src/permission/permission.ts";
import { createServices } from "../../src/port/port.ts";

const question = {
  subject: { type: "identity", id: "u:1" },
  action: "read",
  resource: { type: "doc", id: "1" },
  context: {},
};

function setup(answer: unknown, options = {}) {
  const fetch = vi.fn<typeof globalThis.fetch>(async () => Response.json(answer));
  const decider = new ZitadelAuthZenDecider(
    { issuer: "https://a.example", fetch, timeoutMs: createServices().timeoutMs },
    { endpoint: "https://pdp.example", ...options },
  );
  const body = () => JSON.parse(String(fetch.mock.calls[0]?.[1]?.body)) as Record<string, unknown>;
  return { decider, fetch, body };
}

const endpoint = "https://pdp.example/v1/one";

function discovery(issuer: string, document: Record<string, unknown>) {
  const fetch = vi.fn<typeof globalThis.fetch>(async (url) =>
    String(url).includes("authzen-configuration")
      ? Response.json(document)
      : Response.json({ decision: true }),
  );
  const decider = new ZitadelAuthZenDecider({
    issuer,
    fetch,
    timeoutMs: createServices().timeoutMs,
  });
  const asked = () => fetch.mock.calls.map(([url]) => String(url));
  return { decider, asked };
}
const two = [question, { ...question, action: "write" }];
const asked = {
  principal: new ZitadelPrincipal({ kind: "user", id: "ada" as never }),
  subject: ZitadelAction.from("read"),
  object: { type: "doc", id: "1" },
};

const answers = (...decisions: boolean[]) => ({
  evaluations: decisions.map((decision) => ({ decision })),
});

describe("Evaluate", () => {
  it("asks one question and reads the decision", async () => {
    const { decider, fetch } = setup({ decision: true });
    await expect(decider.evaluate([question])).resolves.toEqual([{ allowed: true }]);
    expect(String(fetch.mock.calls[0]?.[0])).toBe("https://pdp.example/access/v1/evaluation");
  });

  it("asks several questions in one call", async () => {
    const { decider, fetch } = setup(answers(true, false));
    await expect(decider.evaluate(two)).resolves.toEqual([{ allowed: true }, { allowed: false }]);
    expect(String(fetch.mock.calls[0]?.[0])).toBe("https://pdp.example/access/v1/evaluations");
  });

  it("encodes IDs for OpenFGA", async () => {
    const { decider, body } = setup({ decision: false }, { idEncoding: "openfga" });
    await decider.evaluate([question]);
    expect(body().subject).toEqual({ type: "identity", id: "u%3A1" });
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

  // OpenFGA answers only the questions up to the first no.
  it("reads a yes and then a no as a refusal of the rest", async () => {
    const { decider } = setup({ evaluations: [{ decision: true }, { decision: false }] });
    await expect(decider.evaluate([...two, question])).resolves.toEqual([
      { allowed: true },
      { allowed: false },
      { allowed: false },
    ]);
  });
});

describe("EvaluateFailsClosed", () => {
  it("fails on anything but a boolean decision", async () => {
    const { decider } = setup({ evaluations: [{ decision: "true" }, { decision: true }] });
    await expect(decider.evaluate([question, question])).rejects.toMatchObject({
      code: "server_unavailable",
    });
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

  it.each([[[true, true, false]], [[true, true, true]]])(
    "refuses the longer answer %j",
    async (decisions) => {
      const { decider } = setup({ evaluations: decisions.map((decision) => ({ decision })) });
      await expect(decider.evaluate([question, question])).rejects.toMatchObject({
        code: "server_unavailable",
      });
    },
  );

  it.each([
    ["status 500", () => new Response("{}", { status: 500 })],
    ["a redirect", () => new Response(null, { status: 302 })],
    ["status 201", () => Response.json({ decision: true }, { status: 201 })],
    ["no decision", () => Response.json({})],
    ["a text as the decision", () => Response.json({ decision: "true" })],
    ["not JSON", () => new Response("yes")],
  ] as const)("fails closed for %s", async (_name, answer) => {
    const { decider, fetch } = setup({});
    fetch.mockImplementation(async () => answer());
    await expect(decider.evaluate([question])).rejects.toThrow();
  });
});

describe("DecideAsksForEveryAnswerAndFindsTheDecisionPoint", () => {
  it("takes a short answer that ends with a no, only for MCP calls", async () => {
    const answer = { evaluations: [{ decision: false }] };
    const { decider, body } = setup(answer);
    await expect(decider.evaluate(two)).resolves.toEqual([{ allowed: false }, { allowed: false }]);
    expect(body().options).toEqual({ evaluations_semantic: "deny_on_first_deny" });
  });

  it("asks for every answer of a decision", async () => {
    const { decider, body } = setup(answers(true, false));
    await expect(decider.decide([asked, asked])).resolves.toEqual([
      { allowed: true },
      { allowed: false },
    ]);
    expect(body().options).toEqual({ evaluations_semantic: "execute_all" });
  });

  it("refuses a short answer to a decision", async () => {
    const { decider } = setup(answers(false));
    await expect(decider.decide([asked, asked])).rejects.toThrow();
  });

  it("refuses a decision without an object", async () => {
    const { decider } = setup({ decision: true });
    const { principal, subject } = asked;
    await expect(decider.decide([{ principal, subject }])).rejects.toMatchObject({
      code: "config_invalid",
    });
  });

  it("fails without a decision point", async () => {
    const { decider } = discovery("https://a.example", {});
    await expect(decider.evaluate([question])).rejects.toThrow();
  });
});

describe("DiscoveryOfTheDecisionPoint", () => {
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

  it.each(["http://localhost:x@evil.example.com", "https://a@pdp.example"])(
    "refuses the endpoint %s",
    (address) => {
      expect(() => setup({}, { endpoint: address })).toThrow("config_invalid (endpoint)");
    },
  );
});

describe("AnAnswerThatIsTooLongIsNoAnswer", () => {
  it.each([
    ["more after the answer", '{"decision":true}{"decision":false}'],
    ["too large", `{"decision":true,"context":"${"a".repeat(2 << 20)}"}`],
    ["cut off", `{"decision":true}${" ".repeat(2 << 20)}x`],
  ])("refuses an answer that is %s", async (_name, text) => {
    const { decider, fetch } = setup({});
    fetch.mockImplementation(async () => new Response(text));
    await expect(decider.evaluate([question])).rejects.toMatchObject({
      code: "server_unavailable",
    });
  });
});

describe("EvaluateAllAsksForEveryAnswer", () => {
  it("asks for every answer", async () => {
    const { decider, body } = setup(answers(true, false));
    await expect(decider.evaluateAll(two)).resolves.toEqual([
      { allowed: true },
      { allowed: false },
    ]);
    expect(body().options).toEqual({ evaluations_semantic: "execute_all" });
  });
});

describe("ABoundTokenGoesWithAProof", () => {
  it("sends the DPoP scheme and a proof", async () => {
    const tokenSource = {
      token: async () => ZitadelAccessToken.from("at"),
      proof: new ZitadelDPoPSender(await fakeSigner()),
    };
    const seen: Request[] = [];
    const fetch: typeof globalThis.fetch = async (input, init) => {
      seen.push(new Request(input, init));
      return Response.json({ decision: true });
    };
    const decider = new ZitadelAuthZenDecider(
      { issuer: "https://a.example", fetch, timeoutMs: createServices().timeoutMs },
      { endpoint: "https://pdp.example", tokenSource },
    );
    const [answer] = await decider.decide([asked]);
    expect(answer?.allowed).toBe(true);
    expect(seen[0]?.headers.get("authorization")).toBe("DPoP at");
    expect(seen[0]?.headers.get("dpop")).not.toBeNull();
  });
});
