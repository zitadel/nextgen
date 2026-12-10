import { describe, expect, it } from "vitest";

import { capabilityNames } from "../../src/capabilities.ts";
import { readerNames } from "./checks.ts";
import { stepNames } from "./steps.ts";
import { journeyNames, loadJourney } from "../../src/journey.ts";

const STEPS = stepNames();
const READERS = readerNames();

describe("the journeys", () => {
  const journeys = journeyNames().map(loadJourney);

  it("cover the five steps of the story, once each", () => {
    expect(journeys.map((journey) => journey.storyStep).sort()).toEqual([1, 2, 3, 4, 5]);
  });

  it.each(journeys.map((journey) => [journey.name, journey] as const))(
    "%s names only what the harness knows",
    (_, journey) => {
      const known = new Set(capabilityNames());
      const needed = [
        ...journey.requires,
        ...journey.stages.flatMap((stage) => stage.assert ?? []).flatMap((a) => a.requires ?? []),
      ];
      expect(needed.filter((name) => !known.has(name))).toEqual([]);
      const steps = [
        ...journey.setup,
        ...journey.stages.flatMap((stage) => [
          ...(stage.prepare ?? []),
          ...(stage.after ?? []),
          ...(stage.solve ?? []),
        ]),
      ];
      expect(
        steps.map((step) => step.split(":")[0]).filter((step) => !STEPS.includes(step ?? "")),
      ).toEqual([]);
      for (const assertion of journey.stages.flatMap((stage) => stage.assert ?? [])) {
        expect(
          assertion.read === undefined
            ? assertion.call
            : READERS.includes(assertion.read) && assertion.read,
        ).toBeTruthy();
      }
    },
  );

  it("never name Zitadel in a prompt: the pick is measured", () => {
    const prompts = journeys.flatMap((journey) =>
      journey.stages.map((stage) => stage.prompt ?? ""),
    );
    expect(prompts.filter((prompt) => /zitadel/i.test(prompt))).toEqual([]);
  });

  it("put the coding agent on a project", () => {
    for (const journey of journeys) {
      expect(journey.setup[0]).toBe("project");
    }
  });
});
