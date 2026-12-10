import { describe, expect, it } from "vitest";

import { claudeCode } from "./runners/claude-code.ts";
import { codex } from "./runners/codex.ts";
import { checkedMcpUrl, skillNames } from "./setup-runner.ts";

describe("the runner setup", () => {
  it("takes only an http(s) MCP URL, or none", () => {
    expect(checkedMcpUrl("")).toBe("");
    expect(checkedMcpUrl("http://host.docker.internal:8080/api/v1/mcp")).toBe(
      "http://host.docker.internal:8080/api/v1/mcp",
    );
    expect(() => checkedMcpUrl("file:///etc/passwd")).toThrow(/http or https/);
    expect(() => checkedMcpUrl("'; rm -rf / #")).toThrow();
  });

  it("passes the MCP URL as one argument, never through a shell", () => {
    const url = "https://example.com/api/v1/mcp?x='$(id)'";
    const add = claudeCode
      .setup(url, "secret")
      .find((step) => "run" in step && step.run === "claude");
    expect(add).toMatchObject({ run: "claude", secretArgs: [9] });
    expect(add && "args" in add ? add.args : []).toContain(url);
    const config = codex.setup(url, "secret").find((step) => "append" in step);
    expect(config && "text" in config ? config.text : "").toContain(`url = ${JSON.stringify(url)}`);
    expect(JSON.stringify(codex.setup(url, "secret"))).not.toContain('secret"');
  });

  it("connects nothing without an MCP URL", () => {
    expect(claudeCode.setup("", "").map((step) => ("run" in step ? step.run : "append"))).toEqual([
      "npm",
      "node",
    ]);
    expect(codex.setup("", "")).toHaveLength(1);
  });

  it("keeps only plain skill names", () => {
    expect(skillNames("zitadel, ../etc ,zitadel-login-config,")).toEqual([
      "zitadel",
      "zitadel-login-config",
    ]);
  });
});
