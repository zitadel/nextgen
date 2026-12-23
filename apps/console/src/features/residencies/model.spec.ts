import { describe, expect, it } from "vitest";

import { cellOfProject, hasCells, initialResidency, platformRegion, projectRegion } from "./model";

const CELLS = [
  { id: "eu1", jurisdiction: "eu", default: true },
  { id: "us1", jurisdiction: "us", default: false },
];

describe("hasCells", () => {
  it("is a deployment that lists a cell", () => {
    expect(hasCells(CELLS)).toBe(true);
  });

  it("is not one that lists none", () => {
    expect(hasCells([])).toBe(false);
  });
});

describe("cellOfProject", () => {
  it.each([
    ["proj_us1_01JZCELLPROJECT0000000000", "us1"],
    ["proj_local_01JZ", "local"],
  ])("reads %s as the cell %s", (id, cell) => {
    expect(cellOfProject(id)).toBe(cell);
  });

  it.each(["proj_platform", "proj_claimme", "proj_US1_01JZ", "proj_us1_01_JZ", "team_us1_01JZ"])(
    "reads no cell in %s",
    (id) => {
      expect(cellOfProject(id)).toBeUndefined();
    },
  );
});

describe("projectRegion", () => {
  it("names the cell with its jurisdiction", () => {
    expect(projectRegion("proj_us1_01JZ", CELLS)).toBe("us1 (US)");
  });

  it("names a cell the platform does not list by its id", () => {
    expect(projectRegion("proj_ap1_01JZ", CELLS)).toBe("ap1");
  });

  it("has none on a deployment without cells", () => {
    expect(projectRegion("proj_local_01JZ", [])).toBeUndefined();
  });
});

describe("platformRegion", () => {
  it("is the built-in cell, labelled", () => {
    expect(platformRegion(CELLS)).toBe("eu1 (EU)");
  });

  it("is unknown when no built-in cell is listed", () => {
    expect(platformRegion([{ id: "us1", jurisdiction: "us", default: false }])).toBeUndefined();
  });
});

describe("initialResidency", () => {
  it("starts from the team's default", () => {
    expect(initialResidency(CELLS, "us1")).toBe("us1");
  });

  it("starts from the platform's default cell when the team names none", () => {
    expect(initialResidency(CELLS)).toBe("eu1");
  });

  it("starts from the platform's default cell when the team names one no longer listed", () => {
    expect(initialResidency(CELLS, "ap1")).toBe("eu1");
  });

  it("has none without cells", () => {
    expect(initialResidency([])).toBeUndefined();
  });
});
