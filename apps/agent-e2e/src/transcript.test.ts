import { describe, expect, it } from "vitest";

import { summarize } from "./transcript.ts";

const assistant = (...content: unknown[]) =>
  JSON.stringify({ type: "assistant", message: { content } });
const result = (extra: Record<string, unknown> = {}) =>
  JSON.stringify({
    type: "result",
    is_error: false,
    num_turns: 4,
    duration_ms: 1000,
    usage: { input_tokens: 10, output_tokens: 5 },
    ...extra,
  });

describe("summarize", () => {
  it("counts a stage that used Zitadel's tools as a pick", () => {
    const summary = summarize([
      assistant({ type: "tool_use", name: "mcp__zitadel__getLoginConfig", input: {} }),
      assistant({ type: "tool_use", name: "Bash", input: { command: "npm i @zitadel/sdk-next" } }),
      assistant({ type: "text", text: "Done." }),
      result(),
    ]);
    expect(summary).toMatchObject({
      picked: "zitadel",
      zitadelCalls: ["getLoginConfig"],
      turns: 4,
      tokens: 15,
      finalText: "Done.",
      ranClean: true,
    });
  });

  it("names another provider the agent reached for", () => {
    const summary = summarize([
      assistant({
        type: "tool_use",
        name: "Bash",
        input: { command: "npm install @clerk/nextjs" },
      }),
      result(),
    ]);
    expect(summary.picked).toBe("clerk");
  });

  it("says none, and not clean, for a turn that failed before acting", () => {
    expect(summarize(["not json", result({ is_error: true })])).toMatchObject({
      picked: "none",
      ranClean: false,
    });
  });
});
