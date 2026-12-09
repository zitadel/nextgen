/**
 * What one stage's transcript amounts to: how long and how costly the agent
 * was, which tools it used, and which identity provider it picked. The lines
 * are Claude Code's stream-json; other runners translate into that shape in
 * the container (container/runners), so this file reads every runner alike.
 */
export interface ToolUse {
  readonly name: string;
  readonly input: unknown;
}

export interface StageSummary {
  readonly turns: number;
  readonly tokens: number;
  readonly ms: number;
  readonly toolUses: ReadonlyArray<ToolUse>;
  /** The Zitadel MCP tools the agent called, in order. */
  readonly zitadelCalls: ReadonlyArray<string>;
  /** `zitadel`, another provider it reached for, or `none`. */
  readonly picked: string;
  readonly finalText: string;
  /** The agent ended its turn cleanly. */
  readonly ranClean: boolean;
}

interface Block {
  readonly type?: string;
  readonly name?: string;
  readonly input?: unknown;
  readonly text?: string;
}

interface Line {
  readonly type?: string;
  readonly is_error?: boolean;
  readonly num_turns?: number;
  readonly duration_ms?: number;
  readonly usage?: Readonly<Record<string, number>>;
  readonly message?: { readonly content?: ReadonlyArray<Block> };
}

const ZITADEL_MCP = /^mcp__zitadel__(.+)$/;

/** Other ways to add sign-in an agent might reach for, as they show in a command or a file it writes. */
const OTHERS: ReadonlyArray<readonly [string, RegExp]> = [
  ["auth0", /\bauth0\b/i],
  ["clerk", /@clerk\/|\bclerk\b/i],
  ["authjs", /next-auth|@auth\/|\bauthjs\b/i],
  ["better-auth", /better-auth/i],
  ["supabase", /@supabase\/|supabase auth/i],
  ["firebase", /firebase\/auth|firebase-admin/i],
  ["workos", /@workos|\bworkos\b/i],
  ["stytch", /\bstytch\b/i],
  ["keycloak", /\bkeycloak\b/i],
  ["cognito", /\bcognito\b/i],
  ["descope", /\bdescope\b/i],
];

const parse = (line: string): Line | undefined => {
  try {
    return JSON.parse(line) as Line;
  } catch {
    return undefined;
  }
};

export function summarize(lines: ReadonlyArray<string>): StageSummary {
  const events = lines.map(parse).filter((event): event is Line => event !== undefined);
  const blocks = events
    .filter((event) => event.type === "assistant")
    .flatMap((event) => event.message?.content ?? []);
  const toolUses = blocks
    .filter((block) => block.type === "tool_use" && typeof block.name === "string")
    .map((block) => ({ name: block.name as string, input: block.input }));
  const zitadelCalls = toolUses.flatMap((use) => {
    const match = ZITADEL_MCP.exec(use.name);
    return match?.[1] === undefined ? [] : [match[1]];
  });
  const actions = toolUses
    .filter((use) => !ZITADEL_MCP.test(use.name))
    .map((use) => JSON.stringify(use.input ?? ""))
    .join("\n");
  const other = OTHERS.find(([, pattern]) => pattern.test(actions))?.[0];
  const results = events.filter((event) => event.type === "result");
  const tokens = results.reduce(
    (sum, result) =>
      sum +
      Object.entries(result.usage ?? {})
        .filter(([key]) => key.endsWith("tokens"))
        .reduce((inner, [, value]) => inner + (typeof value === "number" ? value : 0), 0),
    0,
  );
  return {
    turns: results.reduce((sum, result) => sum + (result.num_turns ?? 0), 0),
    tokens,
    ms: results.reduce((sum, result) => sum + (result.duration_ms ?? 0), 0),
    toolUses,
    zitadelCalls,
    picked: zitadelCalls.length > 0 ? "zitadel" : (other ?? "none"),
    finalText:
      blocks.filter((block) => block.type === "text" && block.text?.trim()).at(-1)?.text ?? "",
    ranClean: results.length > 0 && results.at(-1)?.is_error !== true,
  };
}
