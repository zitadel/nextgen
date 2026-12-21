import {
  DOT_SEGMENT_PATHS,
  HOSTILE_PATHS,
  LOCAL_PATHS,
} from "@zitadel/vitest-config/hostile-paths";
import { afterEach, describe, expect, it } from "vitest";

import { returnPathFromLocation } from "./return-path.js";

describe("returnPathFromLocation", () => {
  afterEach(() => {
    history.replaceState(null, "", "/");
  });

  it.each([...LOCAL_PATHS, ...DOT_SEGMENT_PATHS])(
    "reads the shared local path for %s",
    (_name, value, resolved) => {
      history.replaceState(null, "", `/login?next=${encodeURIComponent(value)}`);

      expect(returnPathFromLocation()).toBe(resolved);
    },
  );

  it.each(HOSTILE_PATHS)("refuses the shared hostile value for %s", (_name, value) => {
    history.replaceState(null, "", `/login?next=${encodeURIComponent(value)}`);

    expect(returnPathFromLocation()).toBeUndefined();
  });

  it("reads the page's next query parameter", () => {
    history.replaceState(null, "", "/login?next=%2Fdashboard%3Ftab%3Droles");

    expect(returnPathFromLocation()).toBe("/dashboard?tab=roles");
  });

  it("refuses a next parameter that names another host", () => {
    history.replaceState(null, "", "/login?next=%2F%2Fevil.example");

    expect(returnPathFromLocation()).toBeUndefined();
  });

  it("is undefined when the page has no next parameter", () => {
    history.replaceState(null, "", "/login?flow=flow_123");

    expect(returnPathFromLocation()).toBeUndefined();
  });
});
