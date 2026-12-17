import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { _setRuntimeForTesting } from "@/runtime/runtime";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "../../../router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

/**
 * The origins section of the project page (#2319). The rows come with the
 * project; add and remove are one request each against the route's project,
 * after which the page re-reads the record.
 */
const PROJECT_ID = "proj_1";
const PROJECT_URL = `http://localhost/api/v1/projects/${PROJECT_ID}`;
const ORIGINS_URL = `http://localhost/api/v1/projects/${PROJECT_ID}/origins`;

interface Origin {
  pattern: string;
  kind: "primary" | "preview";
}

const PRIMARY: Origin = { pattern: "https://app.acme.com", kind: "primary" };
const PREVIEW: Origin = { pattern: "https://*-acmeinc.vercel.app", kind: "preview" };

// The page also reads the project's role assignments and variables; empty answers keep
// these tests about the origins.
beforeEach(() =>
  server.use(
    http.post(`http://localhost/api/v1/projects/:projectId/role_assignments/query`, () =>
      HttpResponse.json({ role_assignments: [] }),
    ),
    http.get("http://localhost/api/v1/projects/:id/members", () =>
      HttpResponse.json({ members: [] }),
    ),
    http.get(`http://localhost/api/v1/projects/:projectId/variables`, () => HttpResponse.json({})),
    http.get(`http://localhost/api/v1/projects/:projectId/deployments`, () =>
      HttpResponse.json({ deployments: [], next_page_token: null }),
    ),
    http.get("http://localhost/api/v1/platform/users/me/projects", () =>
      HttpResponse.json({ projects: [{ id: PROJECT_ID, name: "River" }] }),
    ),
  ),
);

/** The project, with `origins` as the server returns them. */
function stubProject(origins: Origin[]) {
  server.use(
    http.get(PROJECT_URL, () =>
      HttpResponse.json({
        id: PROJECT_ID,
        name: "River",
        origins,
        created_at: "2026-07-08T09:00:00Z",
        updated_at: "2026-07-08T09:00:00Z",
      }),
    ),
  );
}

async function renderProject() {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath("/project", PROJECT_ID)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

async function origins() {
  return within(await screen.findByRole("region", { name: "Origins" }));
}

async function openAddOrigin() {
  await userEvent.click((await origins()).getByRole("button", { name: "Add origin" }));
  const dialog = within(await screen.findByRole("dialog"));
  return {
    dialog,
    pattern: dialog.getByRole("textbox", { name: "URL" }),
    preview: dialog.getByRole("radio", { name: /^Preview/ }),
    // The dialog's own submit, not the trigger that shares its label.
    submit: dialog.getByRole("button", { name: "Add origin" }),
  };
}

describe("project origins", () => {
  it("lists each pattern under its kind, primary first", async () => {
    stubProject([PREVIEW, PRIMARY]);
    await renderProject();

    const section = await origins();
    const [first, second] = section.getAllByRole("listitem");
    expect(section.getAllByRole("listitem")).toHaveLength(2);
    expect(first).toHaveTextContent("Primary");
    // An exact origin opens what it serves; a wildcard pattern opens nothing,
    // so it is text.
    expect(within(first!).getByRole("link", { name: PRIMARY.pattern })).toHaveAttribute(
      "href",
      PRIMARY.pattern,
    );
    expect(second).toHaveTextContent("Preview");
    expect(within(second!).queryByRole("link")).toBeNull();
    expect(second).toHaveTextContent(PREVIEW.pattern);
    expect(section.getByRole("button", { name: `Copy ${PREVIEW.pattern}` })).toBeInTheDocument();
  });

  it("draws the card's action outlined and a row's menu vertical", async () => {
    stubProject([PRIMARY]);
    await renderProject();

    const section = await origins();
    expect(section.getByRole("button", { name: "Add origin" })).toHaveAttribute(
      "data-variant",
      "outline",
    );
    expect(
      section
        .getByRole("button", { name: `Actions for ${PRIMARY.pattern}` })
        .querySelector("svg.lucide-ellipsis-vertical"),
    ).not.toBeNull();
  });

  it("says that only a loopback origin is admitted while the list is empty", async () => {
    stubProject([]);
    await renderProject();

    expect((await origins()).getByText(/only a loopback origin is admitted/i)).toBeInTheDocument();
  });

  it("adds a primary origin to the route's project and re-reads it", async () => {
    stubProject([]);
    const added: { pattern: string; kind: string }[] = [];
    server.use(
      http.post(ORIGINS_URL, async ({ request }) => {
        const body = (await request.json()) as Origin;
        added.push(body);
        // The next read carries it, as the server would.
        stubProject([body]);
        return HttpResponse.json(body, { status: 201 });
      }),
    );
    await renderProject();

    const form = await openAddOrigin();
    expect(form.submit).toBeDisabled();
    await userEvent.type(form.pattern, PRIMARY.pattern);
    await userEvent.click(form.submit);

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(added).toEqual([PRIMARY]);
    expect(
      await (await origins()).findByRole("link", { name: PRIMARY.pattern }),
    ).toBeInTheDocument();
  });

  it("sends the chosen kind", async () => {
    stubProject([]);
    const added: Origin[] = [];
    server.use(
      http.post(ORIGINS_URL, async ({ request }) => {
        const body = (await request.json()) as Origin;
        added.push(body);
        return HttpResponse.json(body, { status: 201 });
      }),
    );
    await renderProject();

    const form = await openAddOrigin();
    await userEvent.click(form.preview);
    await userEvent.type(form.pattern, PREVIEW.pattern);
    await userEvent.click(form.submit);

    await waitFor(() => expect(added).toEqual([PREVIEW]));
  });

  it("shows the server's refusal on the field and keeps the dialog open", async () => {
    stubProject([]);
    const message = "a primary origin is an exact URL, no wildcard";
    server.use(
      http.post(ORIGINS_URL, () =>
        HttpResponse.json({ code: "origin.primary_not_exact", message }, { status: 400 }),
      ),
    );
    await renderProject();

    const form = await openAddOrigin();
    await userEvent.type(form.pattern, PREVIEW.pattern);
    await userEvent.click(form.submit);

    // ADR 030: the message is the server's wording, started as a sentence, and
    // the field it refused is marked.
    expect(
      await form.dialog.findByText("A primary origin is an exact URL, no wildcard"),
    ).toBeInTheDocument();
    expect(form.pattern).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    // The same request would be refused again.
    expect(form.submit).toBeDisabled();

    // Editing the pattern withdraws the message: it described the old one.
    await userEvent.type(form.pattern, "x");
    expect(form.dialog.queryByText(message)).toBeNull();
    expect(form.submit).toBeEnabled();
  });

  it("words a malformed URL for the chosen kind", async () => {
    stubProject([]);
    server.use(
      http.post(ORIGINS_URL, () =>
        HttpResponse.json(
          { code: "origin.invalid", message: "origin: must be scheme://host[:port]" },
          { status: 400 },
        ),
      ),
    );
    await renderProject();

    const form = await openAddOrigin();
    await userEvent.type(form.pattern, "app.example.com");
    await userEvent.click(form.submit);
    expect(
      await form.dialog.findByText("Enter a valid origin URL, e.g. https://app.example.com."),
    ).toBeInTheDocument();
    expect(form.pattern).toHaveAttribute("aria-invalid", "true");
    // The hint stays over the refusal, and the field is described by both.
    expect(form.pattern).toHaveAccessibleDescription(
      "The exact URL your app is served from, with no path. Enter a valid origin URL, e.g. https://app.example.com.",
    );

    await userEvent.click(form.preview);
    await userEvent.type(form.pattern, "x");
    await userEvent.click(form.submit);
    expect(
      await form.dialog.findByText("Enter a valid URL pattern, e.g. https://pr-*.example.com."),
    ).toBeInTheDocument();
  });

  it("names the kind that holds a URL the server refuses under the other", async () => {
    stubProject([]);
    server.use(
      http.post(ORIGINS_URL, () =>
        HttpResponse.json(
          { code: "origin.kind_conflict", message: "origin: the pattern is already stored" },
          { status: 409 },
        ),
      ),
    );
    await renderProject();

    const form = await openAddOrigin();
    await userEvent.click(form.preview);
    await userEvent.type(form.pattern, PRIMARY.pattern);
    await userEvent.click(form.submit);

    expect(
      await form.dialog.findByText(
        "This URL is already added as a Primary origin. Choose a different URL or remove the existing origin first.",
      ),
    ).toBeInTheDocument();
  });

  it("answers a URL the project already holds without asking the server", async () => {
    stubProject([PRIMARY, PREVIEW]);
    let added = 0;
    server.use(
      http.post(ORIGINS_URL, () => {
        added += 1;
        return HttpResponse.json(PRIMARY, { status: 201 });
      }),
    );
    await renderProject();

    // The server trims a pattern before storing it, so that is what is compared.
    const form = await openAddOrigin();
    await userEvent.type(form.pattern, ` ${PRIMARY.pattern} `);
    await userEvent.click(form.submit);

    expect(
      await form.dialog.findByText(
        "This URL is already added as a Primary origin. Choose a different URL or remove the existing origin first.",
      ),
    ).toBeInTheDocument();
    expect(form.pattern).toHaveAttribute("aria-invalid", "true");
    expect(form.submit).toBeDisabled();
    expect(added).toBe(0);
  });

  it("removes an origin after confirmation", async () => {
    stubProject([PRIMARY, PREVIEW]);
    const removed: { pattern: string }[] = [];
    server.use(
      http.post(`${ORIGINS_URL}/remove`, async ({ request }) => {
        removed.push((await request.json()) as { pattern: string });
        stubProject([PREVIEW]);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await renderProject();

    const section = await origins();
    await userEvent.click(section.getByRole("button", { name: `Actions for ${PRIMARY.pattern}` }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove" }));

    const confirm = within(await screen.findByRole("alertdialog"));
    expect(confirm.getByText(/Users on app\.acme\.com can no longer log in/)).toBeInTheDocument();
    await userEvent.click(confirm.getByRole("button", { name: "Remove origin" }));

    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(removed).toEqual([{ pattern: PRIMARY.pattern }]);
    await waitFor(() =>
      expect(
        within(screen.getByRole("region", { name: "Origins" })).queryByRole("link"),
      ).toBeNull(),
    );
  });

  it("says that removing the only origin admits only a loopback origin", async () => {
    stubProject([PRIMARY]);
    await renderProject();

    const section = await origins();
    await userEvent.click(section.getByRole("button", { name: `Actions for ${PRIMARY.pattern}` }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove" }));

    const confirm = within(await screen.findByRole("alertdialog"));
    expect(confirm.getByText(/only origin/)).toBeInTheDocument();
    expect(confirm.queryByText(/can no longer log in/)).toBeNull();
  });

  describe("edit", () => {
    /**
     * Every origin write, in the order the server received it. `refuse` names
     * the patterns whose add is refused.
     */
    function recordWrites(fail: { refuse?: string[]; remove?: number } = {}) {
      const writes: string[] = [];
      server.use(
        http.post(ORIGINS_URL, async ({ request }) => {
          const body = (await request.json()) as Origin;
          writes.push(`add ${body.kind} ${body.pattern}`);
          if (fail.refuse?.includes(body.pattern)) {
            return HttpResponse.json(
              { code: "origin.invalid", message: "refused" },
              { status: 400 },
            );
          }
          return HttpResponse.json(body, { status: 201 });
        }),
        http.post(`${ORIGINS_URL}/remove`, async ({ request }) => {
          const body = (await request.json()) as { pattern: string };
          writes.push(`remove ${body.pattern}`);
          if (fail.remove) {
            return HttpResponse.json(
              { code: "internal", message: "down" },
              { status: fail.remove },
            );
          }
          return new HttpResponse(null, { status: 204 });
        }),
      );
      return writes;
    }

    async function openEdit(pattern: string) {
      const section = await origins();
      await userEvent.click(section.getByRole("button", { name: `Actions for ${pattern}` }));
      await userEvent.click(await screen.findByRole("menuitem", { name: "Edit" }));
      const dialog = within(await screen.findByRole("dialog", { name: "Edit origin" }));
      return {
        dialog,
        url: dialog.getByRole("textbox", { name: "URL" }),
        preview: dialog.getByRole("radio", { name: /^Preview/ }),
        save: dialog.getByRole("button", { name: "Save" }),
      };
    }

    it("opens with the origin's kind and URL filled in", async () => {
      stubProject([PREVIEW]);
      await renderProject();

      const form = await openEdit(PREVIEW.pattern);
      expect(form.url).toHaveValue(PREVIEW.pattern);
      expect(form.preview).toBeChecked();
    });

    it("removes the old pattern before adding the new one", async () => {
      stubProject([PRIMARY]);
      const writes = recordWrites();
      await renderProject();

      const form = await openEdit(PRIMARY.pattern);
      await userEvent.clear(form.url);
      await userEvent.type(form.url, "https://app2.acme.com");
      await userEvent.click(form.save);

      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      // The remove is the more guarded request, so a refusal there changes
      // nothing.
      expect(writes).toEqual([`remove ${PRIMARY.pattern}`, "add primary https://app2.acme.com"]);
    });

    it("removes the pattern before adding it back under the other kind", async () => {
      stubProject([PRIMARY]);
      const writes = recordWrites();
      await renderProject();

      const form = await openEdit(PRIMARY.pattern);
      await userEvent.click(form.preview);
      await userEvent.click(form.save);

      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      // The same pattern cannot be held under two kinds at once.
      expect(writes).toEqual([`remove ${PRIMARY.pattern}`, `add preview ${PRIMARY.pattern}`]);
    });

    it("holds Save while nothing changed", async () => {
      stubProject([PRIMARY]);
      const writes = recordWrites();
      await renderProject();

      const form = await openEdit(PRIMARY.pattern);
      expect(form.save).toBeDisabled();

      // A change frees it; undoing the change holds it again.
      await userEvent.type(form.url, "x");
      expect(form.save).toBeEnabled();
      await userEvent.type(form.url, "{backspace}");
      expect(form.save).toBeDisabled();
      expect(writes).toEqual([]);
    });

    it("refuses a rename to a URL the project already holds, before any write", async () => {
      stubProject([PRIMARY, PREVIEW]);
      const writes = recordWrites();
      await renderProject();

      // The add would be answered as done, and the origin renamed from would be gone.
      const form = await openEdit(PRIMARY.pattern);
      await userEvent.clear(form.url);
      await userEvent.type(form.url, PREVIEW.pattern);
      await userEvent.click(form.save);

      expect(
        await form.dialog.findByText(
          "This URL is already added as a Preview origin. Choose a different URL or remove the existing origin first.",
        ),
      ).toBeInTheDocument();
      expect(writes).toEqual([]);
    });

    it("puts the origin back and shows the refusal when the new one is refused", async () => {
      stubProject([PRIMARY]);
      const writes = recordWrites({ refuse: ["https://app2.acme.com"] });
      await renderProject();

      const form = await openEdit(PRIMARY.pattern);
      await userEvent.clear(form.url);
      await userEvent.type(form.url, "https://app2.acme.com");
      await userEvent.click(form.save);

      // The project ends as it began, and the refusal is worded for its kind.
      expect(
        await form.dialog.findByText("Enter a valid origin URL, e.g. https://app.example.com."),
      ).toBeInTheDocument();
      expect(writes).toEqual([
        `remove ${PRIMARY.pattern}`,
        "add primary https://app2.acme.com",
        `add primary ${PRIMARY.pattern}`,
      ]);
      expect(screen.getByRole("dialog")).toBeInTheDocument();
    });

    it("says what is left when the origin cannot be put back either", async () => {
      stubProject([PRIMARY]);
      recordWrites({ refuse: ["https://app2.acme.com", PRIMARY.pattern] });
      await renderProject();

      const form = await openEdit(PRIMARY.pattern);
      await userEvent.clear(form.url);
      await userEvent.type(form.url, "https://app2.acme.com");
      await userEvent.click(form.save);

      expect(
        await screen.findByText(
          `${PRIMARY.pattern} was removed, but could not be put back. Refused`,
        ),
      ).toBeInTheDocument();
    });
  });
});

describe("OAuth issuers", () => {
  const STAGING: Origin = { pattern: "https://staging.acme.com", kind: "primary" };
  const NOT_SERVED: Origin = { pattern: "https://new.acme.com", kind: "primary" };
  const issuer = (origin: Origin) => `${origin.pattern}/__nextgen/oauth/${PROJECT_ID}`;

  // The server runs its OAuth authorization server unless a test says otherwise.
  beforeEach(() => _setRuntimeForTesting({ mode: "standalone", oauth_enabled: true }));

  /**
   * The live primary deployment serves `served`, its release (embedded, as
   * `expand=release` carries it) with OAuth `enabled`.
   */
  function serveLive(served: Origin[], enabled: boolean) {
    server.use(
      http.get(`http://localhost/api/v1/projects/:projectId/deployments`, () =>
        HttpResponse.json({
          deployments: [
            {
              id: "dep_live",
              project_id: PROJECT_ID,
              release_id: "rel_1",
              kind: "primary",
              targets: served.map((origin) => ({ origin: origin.pattern })),
              status: "live",
              deployed_at: "2026-07-08T09:00:00Z",
              metadata: { reason: "deploy", message: null, rollback_to: null, deployed_by: null },
              release: {
                id: "rel_1",
                project_id: PROJECT_ID,
                content_hash: `sha256:${"0".repeat(64)}`,
                metadata: { created_at: "2026-07-08T09:00:00Z" },
                revoked_at: null,
                pointers: [{ kind: "oauth", handle: "default", revision_id: "oauthset_1" }],
              },
            },
          ],
          next_page_token: null,
        }),
      ),
      http.get(`http://localhost/api/v1/projects/:projectId/oauth_settings/oauthset_1`, () =>
        HttpResponse.json({
          id: "oauthset_1",
          created_at: "2026-07-08T09:00:00Z",
          oauth: { enabled },
        }),
      ),
    );
  }

  /** The origin's list item. */
  async function row(origin: Origin) {
    const section = await origins();
    return within(
      section
        .getAllByRole("listitem")
        .find((item) => item.textContent?.includes(origin.pattern)) as HTMLElement,
    );
  }

  it("gives each served primary origin its own issuer URL and metadata link", async () => {
    stubProject([PRIMARY, STAGING, PREVIEW]);
    serveLive([PRIMARY, STAGING], true);
    await renderProject();

    for (const origin of [PRIMARY, STAGING]) {
      const item = await row(origin);
      expect(await item.findByText(issuer(origin))).toBeInTheDocument();
      expect(item.getByRole("button", { name: `Copy ${issuer(origin)}` })).toBeInTheDocument();
      expect(
        item.getByRole("link", { name: `OAuth metadata for ${origin.pattern}` }),
      ).toHaveAttribute(
        "href",
        `${origin.pattern}/.well-known/oauth-authorization-server/__nextgen/oauth/${PROJECT_ID}`,
      );
    }
    // A preview origin is never an issuer.
    const preview = await row(PREVIEW);
    expect(preview.queryByText(/OAuth/)).toBeNull();
  });

  /** The status over the origins: the label's parent is the row. */
  async function status() {
    return (await (await origins()).findByText("OAuth authorization server")).parentElement;
  }

  it("says Enabled once, over the origins", async () => {
    stubProject([PRIMARY, STAGING, PREVIEW]);
    serveLive([PRIMARY, STAGING], true);
    await renderProject();

    expect(await status()).toHaveTextContent("OAuth authorization serverEnabled");
    expect((await status())?.closest("li")).toBeNull();
  });

  it("says Disabled with OAuth off, and No live deployment for an origin nothing serves", async () => {
    stubProject([PRIMARY, NOT_SERVED]);
    serveLive([PRIMARY], false);
    await renderProject();

    expect(await status()).toHaveTextContent("Disabled");
    expect((await row(NOT_SERVED)).getByText("No live deployment")).toBeInTheDocument();
    expect((await row(PRIMARY)).queryByText("No live deployment")).toBeNull();
    expect(screen.queryByText(/__nextgen/)).toBeNull();
  });

  it("says Off on this server, with no issuer, while the server runs without OAuth", async () => {
    _setRuntimeForTesting({ mode: "standalone", oauth_enabled: false });
    stubProject([PRIMARY, NOT_SERVED]);
    serveLive([PRIMARY], true);
    await renderProject();

    expect(await status()).toHaveTextContent("Off on this server");
    expect(screen.queryByText("No live deployment")).toBeNull();
    expect(screen.queryByText(/__nextgen/)).toBeNull();
    expect(screen.queryByRole("link", { name: /OAuth metadata/ })).toBeNull();
  });

  it("says No live deployment and no status while nothing is deployed", async () => {
    stubProject([PRIMARY]);
    await renderProject();

    expect(await (await row(PRIMARY)).findByText("No live deployment")).toBeInTheDocument();
    expect(screen.queryByText("OAuth authorization server")).toBeNull();
  });

  it("says no status while the live deployment serves none of the listed origins", async () => {
    stubProject([NOT_SERVED]);
    serveLive([PRIMARY], true);
    await renderProject();

    expect(await (await row(NOT_SERVED)).findByText("No live deployment")).toBeInTheDocument();
    expect(screen.queryByText("OAuth authorization server")).toBeNull();
  });

  it("says no status for a project with preview origins alone", async () => {
    stubProject([PREVIEW]);
    serveLive([PRIMARY], true);
    await renderProject();

    await row(PREVIEW);
    expect(screen.queryByText("OAuth authorization server")).toBeNull();
  });

  it("says Unknown, and nothing of the origins, when the deployment cannot be read", async () => {
    stubProject([PRIMARY]);
    server.use(
      http.get(`http://localhost/api/v1/projects/:projectId/deployments`, () =>
        HttpResponse.json({ code: "internal", message: "down" }, { status: 500 }),
      ),
    );
    await renderProject();

    expect(await status()).toHaveTextContent("Unknown");
    expect(screen.queryByText("No live deployment")).toBeNull();
  });

  it("says Unknown, and what is not deployed, when the settings cannot be read", async () => {
    stubProject([PRIMARY, STAGING]);
    serveLive([PRIMARY], true);
    server.use(
      http.get(`http://localhost/api/v1/projects/:projectId/oauth_settings/:id`, () =>
        HttpResponse.json({ code: "internal", message: "down" }, { status: 500 }),
      ),
    );
    await renderProject();

    expect(await status()).toHaveTextContent("Unknown");
    expect((await row(PRIMARY)).queryByText("No live deployment")).toBeNull();
    expect((await row(STAGING)).getByText("No live deployment")).toBeInTheDocument();
    expect(screen.queryByText(/__nextgen/)).toBeNull();
  });

  it("names the issuer an edit ends before it is saved", async () => {
    stubProject([PRIMARY, STAGING]);
    serveLive([PRIMARY, STAGING], true);
    await renderProject();

    await (await row(PRIMARY)).findByText(issuer(PRIMARY));
    await userEvent.click(
      (await origins()).getByRole("button", { name: `Actions for ${PRIMARY.pattern}` }),
    );
    await userEvent.click(await screen.findByRole("menuitem", { name: "Edit" }));
    const dialog = within(await screen.findByRole("dialog", { name: "Edit origin" }));
    // Unchanged, nothing ends.
    expect(dialog.queryByRole("alert")).toBeNull();

    await userEvent.click(dialog.getByRole("radio", { name: /^Preview/ }));
    const alert = within(dialog.getByRole("alert"));
    expect(alert.getByText(issuer(PRIMARY)).parentElement).toHaveTextContent(
      "a preview origin is not an issuer.",
    );
    expect(alert.getByText(/no longer be able to start a new OAuth sign-in/)).toBeInTheDocument();

    await userEvent.click(dialog.getByRole("radio", { name: /^Primary/ }));
    await userEvent.type(dialog.getByRole("textbox", { name: "URL" }), "x");
    expect(
      within(dialog.getByRole("alert")).getByText(issuer(PRIMARY)).parentElement,
    ).toHaveTextContent("the new URL has no live deployment until the next deploy.");
  });

  it("names the issuer a remove ends", async () => {
    stubProject([PRIMARY, STAGING]);
    serveLive([PRIMARY, STAGING], true);
    await renderProject();

    await (await row(STAGING)).findByText(issuer(STAGING));
    await userEvent.click(
      (await origins()).getByRole("button", { name: `Actions for ${STAGING.pattern}` }),
    );
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove" }));
    const confirm = within(await screen.findByRole("alertdialog"));
    expect(confirm.getByText(issuer(STAGING)).parentElement).toHaveTextContent(
      "a removed origin is not an issuer.",
    );
  });

  it("names no issuer when removing an origin with OAuth off", async () => {
    stubProject([PRIMARY, STAGING]);
    serveLive([PRIMARY, STAGING], false);
    await renderProject();

    expect(await status()).toHaveTextContent("Disabled");
    await userEvent.click(
      (await origins()).getByRole("button", { name: `Actions for ${STAGING.pattern}` }),
    );
    await userEvent.click(await screen.findByRole("menuitem", { name: "Remove" }));
    const confirm = within(await screen.findByRole("alertdialog"));
    expect(confirm.queryByRole("alert")).toBeNull();
  });
});
