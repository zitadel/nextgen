import { describe, expect, it } from "vitest";

import { summarize } from "../../src/transcript.ts";
import { codex } from "./codex.ts";

describe("the codex runner", () => {
  it("translates Codex's JSONL into the stream-json the host reads", () => {
    const lines = [
      { type: "thread.started", thread_id: "th_1" },
      {
        type: "item.completed",
        item: { type: "mcp_tool_call", server: "zitadel", tool: "getProject", arguments: {} },
      },
      { type: "item.completed", item: { type: "command_execution", command: "npm i next" } },
      { type: "item.completed", item: { type: "agent_message", text: "Done." } },
      { type: "turn.completed", usage: { input_tokens: 7, output_tokens: 3 } },
    ].flatMap((event) => codex.normalize(JSON.stringify(event)));
    expect(summarize(lines)).toMatchObject({
      picked: "zitadel",
      zitadelCalls: ["getProject"],
      tokens: 10,
      finalText: "Done.",
      ranClean: true,
    });
    expect(JSON.parse(lines[0] ?? "")).toEqual({
      type: "system",
      subtype: "init",
      session_id: "th_1",
    });
  });

  it("resumes a thread by id", () => {
    expect(
      codex.turn({ prompt: "p", model: "m", maxTurns: 1, sessionId: "th_1" }).args.slice(0, 3),
    ).toEqual(["exec", "resume", "th_1"]);
  });
});
