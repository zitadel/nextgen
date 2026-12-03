import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";
import { parse } from "yaml";

import { type AnalyticsTarget, sendEvent } from "./send";

/**
 * `docs/product-analytics-events.yaml` is the contract for what the console
 * may send to Mixpanel: a name in a saved report cannot be renamed later, so
 * the event the sink builds is held to the catalog here.
 */
const catalogPath = join(import.meta.dirname, "../../../../docs/product-analytics-events.yaml");

/** What Mixpanel's track API takes beside an event's properties. */
const TRANSPORT = ["token", "time"];

const target: AnalyticsTarget = {
  environment: "production",
  header: { surface: "console", console_version: "1.2.3", server_kind: "self_hosted" },
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the console's Mixpanel events against the catalog", () => {
  it("sends viewed_page with the header and exactly the properties the catalog lists", async () => {
    const catalog = parse(await readFile(catalogPath, "utf8"));
    const listed = catalog.components.console.events.viewed_page;
    const fetchMock = vi.fn<typeof fetch>(async () => new Response());
    vi.stubGlobal("fetch", fetchMock);

    sendEvent("viewed_page", { page: "/users", view: "list" }, target, "usr_1");
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalled());

    const body = fetchMock.mock.calls[0]?.[1]?.body;
    if (!(body instanceof URLSearchParams)) throw new Error("no event was sent");
    const sent = JSON.parse(body.get("data") ?? "")[0].properties;
    const header = (catalog.header.properties as string[]).map((name) =>
      name.replace("<surface>", "console"),
    );

    expect(listed.status).toBe("emitted");
    expect(listed.destinations).toEqual(["mixpanel"]);
    expect(Object.keys(sent).sort()).toEqual(
      [...TRANSPORT, ...header, ...listed.properties].sort(),
    );
  });
});
