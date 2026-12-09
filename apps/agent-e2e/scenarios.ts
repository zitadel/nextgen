/**
 * One way of running the story: which agent runner and model drive it, and
 * whether the developer's prompt names Zitadel. The Zitadel MCP server is
 * connected to the agent either way, as it is for a developer who installed
 * it once; an unnamed scenario measures whether the agent picks it.
 */
export interface Scenario {
  readonly name: string;
  /** A runner in container/runners: `claude-code` or `codex`. */
  readonly runner: string;
  readonly model: string;
  /** The prompt says to use Zitadel. */
  readonly named: boolean;
  readonly enabled: boolean;
}

/**
 * Every scenario the eval knows. Only the enabled ones run by default, each as
 * its own Vitest project; `EVAL_SCENARIOS=codex,sonnet-named` runs exactly
 * those names instead, enabled or not.
 */
export const scenarios: ReadonlyArray<Scenario> = [
  { name: "opus", runner: "claude-code", model: "claude-opus-5-5", named: false, enabled: true },
  {
    name: "sonnet",
    runner: "claude-code",
    model: "claude-sonnet-5-5",
    named: false,
    enabled: true,
  },
  {
    name: "sonnet-named",
    runner: "claude-code",
    model: "claude-sonnet-5-5",
    named: true,
    enabled: false,
  },
  { name: "haiku", runner: "claude-code", model: "claude-haiku-5-5", named: false, enabled: false },
  { name: "codex", runner: "codex", model: "gpt-5-codex", named: false, enabled: false },
];

export function selectScenarios(all: ReadonlyArray<Scenario>, only = ""): ReadonlyArray<Scenario> {
  const names = only
    .split(",")
    .map((name) => name.trim())
    .filter(Boolean);
  return names.length === 0
    ? all.filter((scenario) => scenario.enabled)
    : all.filter((scenario) => names.includes(scenario.name));
}
