/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import type { GetMyUser200 } from "@zitadel/api/generated/model";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { HttpResponse, http } from "msw";
import type { Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect } from "vitest";

import {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
  type ZitadelRemixHandle,
} from "../../components";

configureZitadel({ projectId: "remix-me", proxyPath: "/__nextgen" });

const PROFILE: GetMyUser200 = {
  id: "ada-lovelace",
  schema: "schema_person",
  attributes: { name: "Ada Lovelace" },
  metadata: {
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    status: "active",
  },
};

const OTHER: GetMyUser200 = {
  ...PROFILE,
  id: "grace-hopper",
  attributes: { name: "Grace Hopper" },
};

const HOOKS = {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
};

/**
 * A self-scoped hook called with a component's handle, as a test passes it.
 */
type SelfRead = (handle: ZitadelRemixHandle) => { readonly status: string };

/**
 * Every self-scoped hook other than {@link useMyProfile}, with the path of the endpoint it reads.
 * Each row runs its hook under a component and checks that the endpoint answers the page.
 */
const OTHER_READS: readonly (readonly [string, SelfRead, string])[] = [
  ["useMyUserSchema", useMyUserSchema, "/users/me/schema"],
  ["useMySessionDetails", useMySessionDetails, "/sessions/me"],
  ["useMySessions", useMySessions, "/users/me/sessions"],
  ["useMyPasskeys", useMyPasskeys, "/users/me/passkeys"],
  ["useMyIdentityLinks", useMyIdentityLinks, "/users/me/identity_links"],
  ["useMyConsents", useMyConsents, "/users/me/consents"],
  ["useMyPasswordState", useMyPasswordState, "/users/me/password"],
  ["useMyAccessTokens", useMyAccessTokens, "/users/me/personal_access_tokens"],
  ["useMyTeams", useMyTeams, "/users/me/teams"],
];

type ProfileResult = ReturnType<typeof useMyProfile>;

/**
 * A component that reads the profile and hands the result to the test.
 *
 * @param handle - The component's handle, with the callback that receives the result.
 * @returns The render function.
 */
function Profile(handle: Handle<{ onRead: (profile: ProfileResult) => void }>) {
  const profile = useMyProfile(handle);
  handle.props.onRead(profile);
  return () => <p>{`${profile.status} ${profile.data?.id ?? "none"}`}</p>;
}

/**
 * A component that renders the status of the self-scoped hook it is given.
 *
 * @param handle - The component's handle, with the hook to call.
 * @returns The render function.
 */
function Status(handle: Handle<{ read: SelfRead }>) {
  const data = handle.props.read(handle);
  return () => <p>{data.status}</p>;
}

describe("self-scoped resource hooks", () => {
  it.each(Object.entries(HOOKS))("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});

describe("the self-scoped hooks other than useMyProfile()", () => {
  it.for(OTHER_READS)("%s reads its endpoint and renders the answer", async (row, { worker }) => {
    const [, read, path] = row;
    const reads: string[] = [];
    worker.use(
      http.get(`*${path}`, ({ request }) => {
        reads.push(new URL(request.url).pathname);
        return HttpResponse.json({});
      }),
    );

    const { $, cleanup } = render(<Status read={read} />);

    await expect.poll(() => $("p")?.textContent).toBe("ready");
    expect(reads.some((pathname) => pathname.endsWith(path))).toBe(true);
    cleanup();
  });
});

describe("useMyProfile()", () => {
  it("renders loading, then the profile the API answers", async ({ worker }) => {
    let release = (): void => {};
    const answered = new Promise<void>((resolve) => {
      release = resolve;
    });
    worker.use(
      http.get("*/users/me", async () => {
        await answered;
        return HttpResponse.json(PROFILE);
      }),
    );

    const { $, cleanup } = render(<Profile onRead={() => {}} />);

    await expect.poll(() => $("p")?.textContent).toBe("loading none");
    release();
    await expect.poll(() => $("p")?.textContent).toBe("ready ada-lovelace");
    cleanup();
  });

  it("renders the error and drops the profile when the API answers 401", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401 },
        );
      }),
    );
    const reads: ProfileResult[] = [];
    const { $, cleanup } = render(<Profile onRead={(result) => reads.push(result)} />);

    const snapshot = await reads[0]?.refresh();

    expect(snapshot).toMatchObject({ status: "error", data: null });
    await expect.poll(() => $("p")?.textContent).toBe("error none");
    cleanup();
  });

  it("refresh() reads the profile again and updates the component", async ({ worker }) => {
    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(PROFILE);
      }),
    );
    const reads: ProfileResult[] = [];
    const { $, cleanup } = render(<Profile onRead={(result) => reads.push(result)} />);
    await reads[0]?.refresh();
    await expect.poll(() => $("p")?.textContent).toBe("ready ada-lovelace");

    worker.use(
      http.get("*/users/me", () => {
        return HttpResponse.json(OTHER);
      }),
    );
    const snapshot = await reads[0]?.refresh();

    expect(snapshot).toMatchObject({ status: "ready", data: { id: "grace-hopper" } });
    await expect.poll(() => $("p")?.textContent).toBe("ready grace-hopper");
    cleanup();
  });
});
