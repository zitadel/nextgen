import { describe, expect, it } from "vitest";

import { orthogonal, risers, roundedPath } from "./orthogonal";

describe("risers", () => {
  it("finds a vertical run wherever two waypoints differ in height", () => {
    const points = [
      { x: 0, y: 10 },
      { x: 100, y: 10, half: 20 },
      { x: 200, y: 50 },
    ];
    // Clear of the label the middle waypoint carries.
    expect(risers(points)).toEqual([{ index: 1, from: 120, to: 200 }]);
  });

  it("measures the free span from the first waypoint, whichever way the run heads", () => {
    const points = [
      { x: 200, y: 50 },
      { x: 100, y: 10, half: 20 },
    ];
    expect(risers(points)).toEqual([{ index: 0, from: 200, to: 120 }]);
  });
});

describe("orthogonal", () => {
  it("passes level through every waypoint, rising at the given lane", () => {
    const points = [
      { x: 0, y: 10 },
      { x: 100, y: 10 },
      { x: 200, y: 50 },
    ];
    expect(orthogonal(points, new Map([[1, 150]]))).toEqual([
      { x: 0, y: 10 },
      { x: 100, y: 10 },
      { x: 150, y: 10 },
      { x: 150, y: 50 },
      { x: 200, y: 50 },
    ]);
  });
});

describe("roundedPath", () => {
  it("rounds a turn by 8px", () => {
    const path = roundedPath([
      { x: 0, y: 0 },
      { x: 50, y: 0 },
      { x: 50, y: 50 },
    ]);
    expect(path).toBe("M0,0 L42,0 Q50,0 50,8 L50,50");
  });

  it("rounds a turn no further than half of its shorter run", () => {
    const path = roundedPath([
      { x: 0, y: 0 },
      { x: 50, y: 0 },
      { x: 50, y: 6 },
      { x: 100, y: 6 },
    ]);
    expect(path).toBe("M0,0 L47,0 Q50,0 50,3 L50,3 Q50,6 53,6 L100,6");
  });
});
