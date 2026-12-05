import { describe, expect, it, vi } from "vitest";

import {
  homeRegionOf,
  noteServedRegion,
  REGION_HEADER,
  regionOfId,
  SERVED_REGION_HEADER,
  withRegionHeader,
} from "./region";

/** A 26-character id body whose region code is `code`. */
function body(code: string): string {
  return `01KBCDEFGH${code}JKMNPQRSTVWXYZ0`;
}

const origin = window.location.origin;

describe("regionOfId", () => {
  it("reads the code 16 characters from the end", () => {
    expect(regionOfId(`proj_${body("N")}`)).toBe("N");
    expect(regionOfId(`user_${body("J")}`)).toBe("J");
  });

  it("reads E for a character that is not a code, or an id too short for one, as the schema does", () => {
    expect(regionOfId(`proj_${body("Z")}`)).toBe("E");
    expect(regionOfId("proj_platform")).toBe("E");
  });
});

describe("homeRegionOf", () => {
  it("takes the project_id parameter first", () => {
    const url = new URL(`/api/v1/users/user_${body("E")}?project_id=proj_${body("H")}`, origin);
    expect(homeRegionOf(url)).toBe("H");
  });

  it("takes the first routed id in the path", () => {
    expect(homeRegionOf(new URL(`/api/v1/projects/proj_${body("K")}/events`, origin))).toBe("K");
  });

  it("routes the platform project, whose id is too short for a code, to E", () => {
    expect(homeRegionOf(new URL("/api/v1/sessions/me?project_id=proj_platform", origin))).toBe("E");
  });

  it("names none for a request that names no project", () => {
    expect(homeRegionOf(new URL("/api/v1/users/me", origin))).toBeUndefined();
    expect(homeRegionOf(new URL("/api/v1/projects/proj_short", origin))).toBeUndefined();
  });
});

describe("withRegionHeader", () => {
  const projectURL = `${origin}/api/v1/projects/proj_${body("N")}`;

  function served(region?: string): Response {
    return new Response(null, {
      status: 204,
      headers: region ? { [SERVED_REGION_HEADER]: region } : {},
    });
  }

  function sentHeaders(next: ReturnType<typeof vi.fn>, call: number): Headers {
    const init = next.mock.calls[call]?.[1] as RequestInit | undefined;
    return new Headers(init?.headers);
  }

  function sentRegion(next: ReturnType<typeof vi.fn>, call: number): string | null {
    return sentHeaders(next, call).get(REGION_HEADER);
  }

  it("names the region once the server has shown it is regional", async () => {
    const next = vi.fn().mockResolvedValue(served("E"));
    const send = withRegionHeader(next, origin);

    await send(projectURL);
    await send(projectURL, { method: "POST", headers: { "Content-Type": "application/json" } });

    expect(sentRegion(next, 0)).toBeNull();
    expect(sentRegion(next, 1)).toBe("N");
    expect(sentHeaders(next, 1).get("Content-Type")).toBe("application/json");
  });

  it("sends a request that names no project to the region of the session's project", async () => {
    const next = vi.fn().mockResolvedValue(served("H"));
    const send = withRegionHeader(next, origin, () => `proj_${body("W")}`);
    await send(`${origin}/api/v1/users/me`);

    await send(`${origin}/api/v1/users/me`);
    await send(projectURL);

    expect(sentRegion(next, 1)).toBe("W");
    expect(sentRegion(next, 2)).toBe("N");
  });

  it("names none on a server without regions", async () => {
    const next = vi.fn().mockResolvedValue(served());
    const send = withRegionHeader(next, origin);

    await send(projectURL);
    await send(projectURL);

    expect(sentRegion(next, 1)).toBeNull();
  });

  it("leaves other origins and a header the caller set alone", async () => {
    const next = vi.fn().mockResolvedValue(served("E"));
    const send = withRegionHeader(next, origin);
    await send(projectURL);

    await send(`https://elsewhere.example/api/v1/projects/proj_${body("N")}`);
    await send(projectURL, { headers: { [REGION_HEADER]: "W" } });

    expect(sentRegion(next, 1)).toBeNull();
    expect(sentRegion(next, 2)).toBe("W");
  });
});

describe("noteServedRegion", () => {
  it("lets the first request of a page load name its region", async () => {
    const next = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    const send = withRegionHeader(next, origin, () => `proj_${body("W")}`);

    noteServedRegion(
      new Response("{}", { headers: { [SERVED_REGION_HEADER]: "H" } }),
      "/console/runtime.json",
    );
    await send(`${origin}/api/v1/users/me`);

    const init = next.mock.calls[0]?.[1] as RequestInit | undefined;
    expect(new Headers(init?.headers).get(REGION_HEADER)).toBe("W");
  });
});
