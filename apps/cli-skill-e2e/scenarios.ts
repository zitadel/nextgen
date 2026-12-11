/**
 * Which skills the agent has: `cli` is the zitadel-cli skill as `skills add`
 * installs it; `mcp` is every skill the server's MCP endpoint serves
 * (zitadel-add-login, zitadel-project and each SDK's), taken from this
 * checkout.
 */
export type SkillSource = "cli" | "mcp";

/** One way of running the journey: which model drives the agent, and whether it has the skill. */
export interface Scenario {
  readonly name: string;
  readonly model: string;
  readonly skill: boolean;
  /** Where its skills come from, when it has any; `cli` when left out. */
  readonly skills?: SkillSource;
  readonly enabled: boolean;
}

/**
 * Every scenario the eval knows. Only the enabled ones run by default, each as
 * its own Vitest project; `EVAL_SCENARIOS=haiku,sonnet-baseline` runs exactly
 * those names instead, enabled or not.
 */
export const scenarios: ReadonlyArray<Scenario> = [
  { name: "opus", model: "claude-opus-5-5", skill: true, enabled: true },
  { name: "sonnet", model: "claude-sonnet-5-5", skill: true, enabled: true },
  { name: "haiku", model: "claude-haiku-4-5-20251001", skill: true, enabled: false },
  { name: "sonnet-baseline", model: "claude-sonnet-5-5", skill: false, enabled: false },
  // Off until a released CLI has `project create`, which zitadel-add-login runs
  // as `npx @zitadel/cli@latest`.
  { name: "opus-mcp", model: "claude-opus-5-5", skill: true, skills: "mcp", enabled: false },
  { name: "sonnet-mcp", model: "claude-sonnet-5-5", skill: true, skills: "mcp", enabled: false },
];

/**
 * Where a scenario's skills come from, or `none` for a baseline.
 *
 * @param scenario - The scenario.
 * @returns The source.
 */
export function skillSourceOf(scenario: Scenario): SkillSource | "none" {
  return scenario.skill ? (scenario.skills ?? "cli") : "none";
}

export function selectScenarios(all: ReadonlyArray<Scenario>, only = ""): ReadonlyArray<Scenario> {
  const names = only
    .split(",")
    .map((name) => name.trim())
    .filter(Boolean);
  return names.length === 0
    ? all.filter((scenario) => scenario.enabled)
    : all.filter((scenario) => names.includes(scenario.name));
}
