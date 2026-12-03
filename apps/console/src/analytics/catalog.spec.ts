import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";
import { parse } from "yaml";

import { signedInUserId } from "@/auth/session";
import { _setRuntimeForTesting } from "@/runtime/runtime";

import { sendEvent } from "./send";

vi.mock("@/auth/session", () => ({ signedInUserId: vi.fn() }));

/**
 * `docs/product-analytics-events.yaml` is the contract for what the console
 * may send to Mixpanel: a name in a saved report cannot be renamed later, so
 * the event the sink builds is held to the catalog here.
 */
const catalogPath = join(import.meta.dirname, "../../../../docs/product-analytics-events.yaml");

/** What Mixpanel's track API takes beside an event's properties. */
const TRANSPORT = ["token", "time"];

/**
 * How the catalog's `user_hash` reaches Mixpanel: in its identity fields
 * beside the browser's id, not under its own name, as from the CLI (ADR 096).
 */
const IDENTITY = { user_hash: ["$user_id", "$device_id"] };

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe("the console's Mixpanel events against the catalog", () => {
  it("sends viewed_page with the header and exactly the properties the catalog lists", async () => {
    const catalog = parse(await readFile(catalogPath, "utf8"));
    const listed = catalog.components.console.events.viewed_page;
    const fetchMock = vi.fn<typeof fetch>(async () => new Response());
    vi.stubGlobal("fetch", fetchMock);

    // Under Vitest's own mode no page sends anything.
    vi.stubEnv("MODE", "development");
    _setRuntimeForTesting({
      mode: "standalone",
      analytics: { server_kind: "self_hosted", server_version: "1.2.3", environment: "production" },
    });
    vi.mocked(signedInUserId).mockReturnValue("usr_1");

    sendEvent("viewed_page", { page: "/users", view: "list" });
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalled());

    const body = fetchMock.mock.calls[0]?.[1]?.body;
    if (!(body instanceof URLSearchParams)) throw new Error("no event was sent");
    const sent = JSON.parse(body.get("data") ?? "")[0].properties;
    const header = (catalog.header.properties as string[]).map((name) =>
      name.replace("<surface>", "console"),
    );

    expect(listed.status).toBe("emitted");
    expect(listed.destinations).toEqual(["mixpanel"]);
    expect(listed.properties).toContain("user_hash");
    expect(Object.keys(sent).sort()).toEqual(
      [
        ...TRANSPORT,
        ...header,
        ...(listed.properties as string[]).flatMap((name) =>
          name === "user_hash" ? IDENTITY.user_hash : [name],
        ),
      ].sort(),
    );
  });
});
