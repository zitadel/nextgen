import { afterEach, describe, expect, it, vi } from "vitest";

import { MOCK_PERSON, MOCK_TEAM } from "./mock";
import type { Directory } from "./ports";

/** `src/systems.ts` as production loads it, fresh: it keeps its systems per module. */
async function inProduction() {
  vi.stubEnv("VERCEL_ENV", "production");
  vi.resetModules();
  return import("./systems");
}

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("the mocks", () => {
  it.each([
    { NEXTGEN_ENV: "", VERCEL_ENV: "", mocks: true },
    { NEXTGEN_ENV: "", VERCEL_ENV: "preview", mocks: true },
    { NEXTGEN_ENV: "", VERCEL_ENV: "production", mocks: false },
    // In a container, off Vercel.
    { NEXTGEN_ENV: "preview", VERCEL_ENV: "", mocks: true },
    { NEXTGEN_ENV: "staging", VERCEL_ENV: "", mocks: false },
    { NEXTGEN_ENV: "production", VERCEL_ENV: "", mocks: false },
  ])(
    "answer with NEXTGEN_ENV '$NEXTGEN_ENV' and VERCEL_ENV '$VERCEL_ENV': $mocks",
    async ({ mocks, ...env }) => {
      for (const [name, value] of Object.entries(env)) vi.stubEnv(name, value);
      vi.resetModules();
      const { NotLiveError, currentSystems } = await import("./systems");
      if (mocks) expect(currentSystems()).toBeDefined();
      else expect(currentSystems).toThrow(NotLiveError);
    },
  );
});

describe("production, until the live adapters land", () => {
  it("runs onboarding's writes on the recorders, which send nothing anywhere", async () => {
    const fetch = vi.fn();
    vi.stubGlobal("fetch", fetch);
    const log = vi.spyOn(console, "info").mockImplementation(() => {});
    const { onboardingSystems } = await inProduction();
    const { hubspot, stripe } = onboardingSystems();

    const contact = await hubspot.upsertContact(MOCK_PERSON);
    const lead = await hubspot.ensureLead(MOCK_PERSON, contact.contact_id);
    const subscriptions = await hubspot.subscribe(MOCK_PERSON);
    const customer = await stripe.ensureCustomer(MOCK_TEAM, MOCK_PERSON);

    expect(fetch).not.toHaveBeenCalled();
    expect(
      [contact, lead, subscriptions, customer].map((write) => write.requests.at(-1)?.label),
    ).toEqual([
      "create the contact of user_mock",
      "create the lead of user_mock on contact contact_mock_user_mock",
      "subscribe user_mock to security",
      "create the customer of team_mock for user_mock",
    ]);
    expect(lead.lead_id).toBe("lead_mock_user_mock");
    expect(customer.customer_id).toBe("cus_mock_team_mock");
    // The log says nothing was sent and names ids only; the email stays in the
    // run's encrypted record.
    const lines = log.mock.calls.map(([line]) => String(line));
    expect(lines.every((line) => /^(hubspot|stripe) \(mock, not sent\): /.test(line))).toBe(true);
    expect(lines.join("\n")).not.toContain(MOCK_PERSON.email);
  });

  it("answers the console's other calls not live, while it reads Zitadel live", async () => {
    const { NotLiveError, rpcSystems } = await inProduction();
    const zitadel = {} as Directory;
    const systems = rpcSystems(zitadel);
    expect(systems.zitadel).toBe(zitadel);
    await expect(systems.stripe.overview(MOCK_TEAM)).rejects.toBeInstanceOf(NotLiveError);
    await expect(systems.hubspot.tickets(MOCK_PERSON)).rejects.toBeInstanceOf(NotLiveError);
  });
});
