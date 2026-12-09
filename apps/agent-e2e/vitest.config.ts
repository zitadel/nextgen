import { journeyNames } from "./src/journey.ts";
import { scenarios, selectScenarios } from "./scenarios.ts";

const MINUTE = 60_000;

/** How many times each scenario runs, as separate projects, for the pick-and-finish rate. */
const repeats = Math.max(1, Number(process.env.EVAL_REPEATS ?? "1"));

/** How many runs go at once; each is a container with the agent and, for some journeys, Shop. */
const parallel = Math.max(1, Number(process.env.EVAL_PARALLEL ?? "2"));

const chosenJourneys = (process.env.EVAL_JOURNEYS ?? "")
  .split(",")
  .map((name) => name.trim())
  .filter(Boolean);
const journeys = journeyNames().filter(
  (name) => chosenJourneys.length === 0 || chosenJourneys.includes(name),
);

/**
 * Each eval project is one scenario × journey × repeat. It spends model
 * tokens and takes minutes, so it runs only on request (`turbo run eval`).
 */
const evals = journeys.flatMap((journey) =>
  selectScenarios(scenarios, process.env.EVAL_SCENARIOS).flatMap((scenario) =>
    Array.from({ length: repeats }, (_, index) => index + 1).map((repeat) => ({
      test: {
        name: `eval:${scenario.name}:${journey}${repeats === 1 ? "" : `:r${repeat}`}`,
        include: ["tests/journey.eval.test.ts"],
        provide: { scenario, repeat, journey },
        testTimeout: 40 * MINUTE,
        hookTimeout: 40 * MINUTE,
      },
    })),
  ),
);

/** Unit tests need no server and no container. */
const unit = {
  test: {
    name: "unit",
    include: ["src/**/*.test.ts", "container/**/*.test.ts", "tests/support/**/*.test.ts"],
  },
};

export default { test: { maxWorkers: parallel, projects: [unit, ...evals] } };
