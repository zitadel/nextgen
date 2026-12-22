import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ALREADY_LIVE_MESSAGE } from "@/features/deployments/components/deploy-sheet";
import { formatDateTime } from "@/lib/date";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "@/router";
import { projectOf } from "@/test/project-of";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

// Absolute base so requests parse under jsdom/undici and MSW can intercept.
const API = "http://localhost/api/v1";
const RELEASES_URL = `${API}/projects/:projectId/releases`;
const DEPLOYMENTS_URL = `${API}/projects/:projectId/deployments`;
const PROJECT_URL = `${API}/projects/proj_test`;

const CREATED_AT = "2026-07-12T16:59:04Z";

const METADATA = {
  message: "Add phone_number to human-user",
  git_sha: "4a5b268343c0ffee0123456789abcdef01234567",
  git_dirty: false,
  created_at: CREATED_AT,
  created_by: "user_dev",
  created_by_type: "human",
};

/** The list entry: a release without its pointers. */
function summary(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    project_id: "proj_test",
    content_hash: `sha256:${"0".repeat(64)}`,
    metadata: METADATA,
    revoked_at: null,
    ...overrides,
  };
}

const SCHEMA = { title: "Customer", objectType: "human-user", type: "object" };
const FLOW = { name: "default-login", user_schema: "human-user", steps: [] };
const BRANDING = { theme: { primary: "#ff0000" } };

/**
 * `GET /releases/{id}` for a release a test does not stub: it pins nothing, so
 * its OAuth authorization server is off. The drawers read it to say so.
 */
beforeEach(() =>
  server.use(
    http.get(`${RELEASES_URL}/:releaseId`, ({ params }) =>
      HttpResponse.json({ ...summary(String(params.releaseId)), pointers: [] }),
    ),
  ),
);

/** `GET /releases/{id}`: the summary plus the pinned set. */
function release(overrides: Record<string, unknown> = {}) {
  return summary("rel_1", {
    pointers: [
      { kind: "flow_definition", handle: "default-login", revision_id: "flow_1" },
      { kind: "schema", handle: "human-user", revision_id: "sch_1" },
      { kind: "branding", handle: "default", revision_id: "br_1" },
    ],
    ...overrides,
  });
}

const DEPLOYED_AT = "2026-10-02T14:52:00Z";

/** One entry of `GET /deployments`: a primary deployment unless told otherwise. */
function deployment(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    project_id: "proj_test",
    release_id: "rel_1",
    kind: "primary",
    targets: [{ origin: "https://app.acme.com" }, { origin: "https://www.acme.com" }],
    status: "live",
    deployed_at: DEPLOYED_AT,
    metadata: { reason: "deploy", message: null, rollback_to: null, deployed_by: null },
    ...overrides,
  };
}

/** `GET /deployments` for the project, newest first; by default nothing has been deployed. */
function serveDeployments(history: unknown[] = []) {
  server.use(http.get(DEPLOYMENTS_URL, () => HttpResponse.json({ deployments: history })));
}

/** The reads behind each pointer of {@link release}, and no deployments. */
function servePointers() {
  serveDeployments();
  server.use(
    http.get(`${API}/projects/:projectId/schemas/revisions/sch_1`, () =>
      HttpResponse.json({
        id: "sch_1",
        revision_id: "sch_1",
        schema: SCHEMA,
        metadata: { created_at: CREATED_AT },
      }),
    ),
    http.get(`${API}/projects/:projectId/flow_definitions/revisions/flow_1`, () =>
      HttpResponse.json({
        id: "flow_1",
        revision_id: "flow_1",
        project_id: "proj_test",
        flow_definition: FLOW,
        created_at: CREATED_AT,
        updated_at: CREATED_AT,
      }),
    ),
    http.get(`${API}/projects/:projectId/branding/revisions/br_1`, () =>
      HttpResponse.json({
        id: "br_1",
        revision_id: "br_1",
        created_at: CREATED_AT,
        branding: BRANDING,
      }),
    ),
  );
}

async function renderAt(path: string) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(path)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("release detail", () => {
  it("shows the header, the pinned revisions by kind, and the metadata", async () => {
    server.use(http.get(`${RELEASES_URL}/rel_1`, () => HttpResponse.json(release())));
    servePointers();
    await renderAt("/releases/rel_1");

    expect(await screen.findByRole("heading", { name: "rel_1" })).toBeInTheDocument();
    // Nothing has been deployed, so no origin serves the release.
    expect(screen.getByText("Inactive")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy Release ID" })).toBeInTheDocument();

    // One h2 per card, in visual order, and the pinned groups as h3s inside
    // the release content card. Each pointer is named by its document.
    const cards = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    expect(cards).toEqual(["Release content", "Deployments of this release", "Metadata"]);
    const groups = screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent);
    expect(groups).toEqual(["User schemas", "Login flows", "Branding"]);
    expect(screen.getAllByRole("heading", { level: 4 })).toHaveLength(3);
    expect(screen.getByRole("button", { name: /^Customer sch_1$/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Default login flow_1$/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Default br_1$/ })).toBeInTheDocument();

    // The metadata card: the message, the abbreviated commit, the author.
    expect(screen.getByText("Add phone_number to human-user")).toBeInTheDocument();
    expect(screen.getByText("4a5b268343")).toBeInTheDocument();
    expect(screen.getByText("user_dev")).toBeInTheDocument();
  });

  it("opens a pointer to show its document", async () => {
    server.use(http.get(`${RELEASES_URL}/rel_1`, () => HttpResponse.json(release())));
    servePointers();
    await renderAt("/releases/rel_1");

    const trigger = await screen.findByRole("button", { name: /^Default login flow_1$/ });
    // Collapsed: the document is not in the tree.
    expect(document.querySelector("pre")).toBeNull();

    await userEvent.click(trigger);

    const region = await screen.findByRole("region", { name: /^Default login flow_1$/ });
    // The viewer tokenises the document into spans, so read the block's text.
    expect(region.querySelector("pre")?.textContent).toContain('"name": "default-login"');
    expect(within(region).getByRole("tab", { name: "YAML" })).toBeInTheDocument();
    expect(within(region).getByText("Edit locally and deploy via CLI.")).toBeInTheDocument();
  });

  it("summarises a pinned policy's settings above its document", async () => {
    serveDeployments();
    let requestedProject: string | null = null;
    server.use(
      http.get(`${RELEASES_URL}/rel_1`, () =>
        HttpResponse.json(
          release({
            pointers: [{ kind: "policy", handle: "password", revision_id: "polrev_1" }],
          }),
        ),
      ),
      http.get(`${API}/projects/:projectId/policies/revisions/polrev_1`, ({ request }) => {
        requestedProject = projectOf(request.url);
        return HttpResponse.json({
          id: "pol_1",
          revision_id: "polrev_1",
          project_id: "proj_test",
          policy: "password",
          config: { min_length: 15, history_depth: 4 },
          created_at: CREATED_AT,
          updated_at: CREATED_AT,
        });
      }),
    );
    await renderAt("/releases/rel_1");

    expect(await screen.findByRole("heading", { name: "Policies" })).toBeInTheDocument();
    expect(requestedProject).toBe("proj_test");
    const trigger = screen.getByRole("button", { name: /^Password policy polrev_1$/ });
    await userEvent.click(trigger);

    const region = await screen.findByRole("region", { name: /^Password policy polrev_1$/ });
    const length = within(region).getByText("Length");
    const source = region.querySelector("pre");
    expect(source).not.toBeNull();
    expect(
      length.compareDocumentPosition(source as Node) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(within(region).getByText("Edit locally and deploy via CLI.")).toBeInTheDocument();
  });

  it("lists a pinned application under its name", async () => {
    serveDeployments();
    let requestedProject: string | null = null;
    server.use(
      http.get(`${RELEASES_URL}/rel_1`, () =>
        HttpResponse.json(
          release({
            pointers: [{ kind: "application", handle: "shop", revision_id: "apprev_1" }],
          }),
        ),
      ),
      http.get(`${API}/projects/:projectId/applications/revisions/apprev_1`, ({ request }) => {
        requestedProject = projectOf(request.url);
        return HttpResponse.json({
          id: "app_1",
          revision_id: "apprev_1",
          slug: "shop",
          declared: true,
          created_at: CREATED_AT,
          updated_at: CREATED_AT,
          definition: { slug: "shop", name: "Shop", clients: [] },
        });
      }),
    );
    await renderAt("/releases/rel_1");

    expect(await screen.findByRole("heading", { name: "Applications" })).toBeInTheDocument();
    expect(requestedProject).toBe("proj_test");
    expect(screen.getByRole("button", { name: /^Shop apprev_1$/ })).toBeInTheDocument();
  });

  it("names a policy from its handle when its revision cannot be read", async () => {
    serveDeployments();
    server.use(
      http.get(`${RELEASES_URL}/rel_1`, () =>
        HttpResponse.json(
          release({
            pointers: [{ kind: "policy", handle: "password", revision_id: "polrev_gone" }],
          }),
        ),
      ),
      http.get(`${API}/projects/:projectId/policies/revisions/polrev_gone`, () =>
        HttpResponse.json(
          { code: "pol.not_found", message: "Policy revision not found" },
          { status: 404 },
        ),
      ),
    );
    await renderAt("/releases/rel_1");

    expect(
      await screen.findByRole("button", { name: /^Password policy polrev_gone$/ }),
    ).toBeInTheDocument();
  });

  it("keeps the screen when a pinned revision cannot be read", async () => {
    serveDeployments();
    server.use(
      http.get(`${RELEASES_URL}/rel_1`, () =>
        HttpResponse.json(
          release({
            pointers: [{ kind: "schema", handle: "human-user", revision_id: "sch_gone" }],
          }),
        ),
      ),
      http.get(`${API}/projects/:projectId/schemas/revisions/sch_gone`, () =>
        HttpResponse.json(
          { code: "schema.not_found", message: "Schema not found" },
          { status: 404 },
        ),
      ),
    );
    await renderAt("/releases/rel_1");

    // The handle stands in for the name the document would have given.
    const trigger = await screen.findByRole("button", { name: /^Human user sch_gone$/ });
    await userEvent.click(trigger);
    expect(
      await screen.findByText("This revision could not be read, so its document cannot be shown."),
    ).toBeInTheDocument();
  });

  it("marks a revoked release", async () => {
    server.use(
      http.get(`${RELEASES_URL}/rel_1`, () =>
        HttpResponse.json(release({ revoked_at: "2026-08-01T00:00:00Z" })),
      ),
    );
    servePointers();
    await renderAt("/releases/rel_1");

    await screen.findByRole("heading", { name: "rel_1" });
    expect(screen.getByText("Revoked")).toBeInTheDocument();
    expect(screen.queryByText("Inactive")).not.toBeInTheDocument();
  });

  it("lists where the release went, marking what is still served", async () => {
    server.use(http.get(`${RELEASES_URL}/rel_1`, () => HttpResponse.json(release())));
    servePointers();
    const preview = deployment("dep_2", {
      kind: "preview",
      targets: [{ origin: "https://acme-k3x9v2.vercel.app" }],
      deployed_at: "2026-10-03T09:00:00Z",
    });
    serveDeployments([preview, deployment("dep_1", { status: "inactive" })]);
    await renderAt("/releases/rel_1");

    const card = (await screen.findByText("Deployments of this release")).closest(
      "[data-slot=card]",
    ) as HTMLElement;
    const rows = within(card).getAllByRole("list");
    expect(rows).toHaveLength(2);
    // The header says the release is live too: the preview still serves it.
    expect(screen.getAllByText("Live")).toHaveLength(2);

    // Newest first: the preview, still served.
    expect(within(card).getByText("Preview")).toBeInTheDocument();
    expect(within(card).getByText("Live")).toBeInTheDocument();
    expect(
      within(card).getByRole("link", { name: "https://acme-k3x9v2.vercel.app" }),
    ).toHaveAttribute("href", "https://acme-k3x9v2.vercel.app");
    // Then the primary deployment, superseded, with each origin it named.
    expect(within(card).getByText("Primary")).toBeInTheDocument();
    expect(within(card).getByText("Inactive")).toBeInTheDocument();
    expect(within(card).getByRole("link", { name: "https://app.acme.com" })).toBeInTheDocument();
    expect(within(card).getByRole("link", { name: "https://www.acme.com" })).toBeInTheDocument();
    expect(within(card).getByText(formatDateTime(DEPLOYED_AT))).toBeInTheDocument();
  });

  it("says when the release has not been deployed", async () => {
    server.use(http.get(`${RELEASES_URL}/rel_1`, () => HttpResponse.json(release())));
    servePointers();
    await renderAt("/releases/rel_1");

    expect(await screen.findByText("This release has not been deployed.")).toBeInTheDocument();
  });

  it("asks for the release's own deployments, page after page", async () => {
    server.use(http.get(`${RELEASES_URL}/rel_1`, () => HttpResponse.json(release())));
    servePointers();
    const asked: (string | null)[] = [];
    server.use(
      http.get(DEPLOYMENTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        asked.push(params.get("release_id"));
        return params.get("page_token") === "next"
          ? HttpResponse.json({
              deployments: [
                deployment("dep_1", {
                  status: "inactive",
                  targets: [{ origin: "https://old.acme.com" }],
                }),
              ],
            })
          : HttpResponse.json({ deployments: [deployment("dep_2")], next_page_token: "next" });
      }),
    );
    await renderAt("/releases/rel_1");

    const card = (await screen.findByText("Deployments of this release")).closest(
      "[data-slot=card]",
    ) as HTMLElement;
    expect(within(card).getAllByRole("list")).toHaveLength(2);
    // The second page's deployment is on the card too.
    expect(within(card).getByRole("link", { name: "https://old.acme.com" })).toBeInTheDocument();
    expect(asked).toEqual(["rel_1", "rel_1"]);
  });

  it("names the selected project on every read", async () => {
    const seen: string[] = [];
    server.use(
      http.get(DEPLOYMENTS_URL, ({ request }) => {
        seen.push(`deployments:${projectOf(request.url)}`);
        return HttpResponse.json({ deployments: [] });
      }),
      http.get(`${RELEASES_URL}/rel_1`, ({ request }) => {
        seen.push(`release:${projectOf(request.url)}`);
        return HttpResponse.json(
          release({
            pointers: [{ kind: "schema", handle: "human-user", revision_id: "sch_1" }],
          }),
        );
      }),
      http.get(`${API}/projects/:projectId/schemas/revisions/sch_1`, ({ request }) => {
        seen.push(`schema:${projectOf(request.url)}`);
        return HttpResponse.json({
          id: "sch_1",
          revision_id: "sch_1",
          schema: SCHEMA,
          metadata: { created_at: CREATED_AT },
        });
      }),
    );
    await renderAt("/releases/rel_1");
    await screen.findByRole("heading", { name: "rel_1" });
    expect(seen.sort()).toEqual(["deployments:proj_test", "release:proj_test", "schema:proj_test"]);
  });
});

describe("release actions", () => {
  const ORIGINS_PROJECT = {
    id: "proj_test",
    name: "Test project",
    origins: [{ pattern: "https://app.acme.com", kind: "primary" }],
    created_at: CREATED_AT,
    updated_at: CREATED_AT,
  };

  /** Opens the header menu and picks `item`. */
  async function pick(item: string) {
    await userEvent.click(await screen.findByRole("button", { name: "Actions for rel_1" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: item }));
  }

  it("revokes a release nothing serves, after asking", async () => {
    servePointers();
    let revoked: string | null | undefined;
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () =>
        HttpResponse.json(revoked === undefined ? release() : release({ revoked_at: revoked })),
      ),
      http.get(DEPLOYMENTS_URL, () =>
        HttpResponse.json({ deployments: [deployment("dep_old", { status: "inactive" })] }),
      ),
      http.post(`${API}/projects/:projectId/releases/rel_1/revoke`, ({ request }) => {
        revoked = "2026-10-21T10:00:00Z";
        return HttpResponse.json(
          release({
            revoked_at: revoked,
            project_id: projectOf(request.url),
          }),
        );
      }),
    );
    await renderAt("/releases/rel_1");

    await pick("Revoke release");
    const dialog = await screen.findByRole("alertdialog", { name: "Revoke release?" });
    expect(
      within(dialog).getByText(
        "This release will no longer be available for use after revocation.",
      ),
    ).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Revoke release" }));

    expect(await screen.findByText("Release revoked")).toBeInTheDocument();
    // The screen reads the release again: revoked, with nothing to deploy or revoke.
    expect(await screen.findByText("Revoked")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Actions for rel_1" })).not.toBeInTheDocument();
  });

  it("refuses to revoke a release an origin serves, without asking the server", async () => {
    servePointers();
    let posted = false;
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () => HttpResponse.json(release())),
      http.get(DEPLOYMENTS_URL, () => HttpResponse.json({ deployments: [deployment("dep_live")] })),
      http.post(`${API}/projects/:projectId/releases/rel_1/revoke`, () => {
        posted = true;
        return HttpResponse.json({ code: "rel.in_use", message: "in use" }, { status: 409 });
      }),
    );
    await renderAt("/releases/rel_1");

    await pick("Revoke release");
    const dialog = await screen.findByRole("alertdialog", { name: "Release cannot be revoked" });
    expect(
      within(dialog).getByText("This release is still used by active deployments."),
    ).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(posted).toBe(false);
  });

  it("shows the server's refusal when an origin took the release meanwhile", async () => {
    servePointers();
    let reads = 0;
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () => {
        reads += 1;
        return HttpResponse.json(release());
      }),
      http.get(DEPLOYMENTS_URL, () => HttpResponse.json({ deployments: [] })),
      http.post(`${API}/projects/:projectId/releases/rel_1/revoke`, () =>
        HttpResponse.json(
          {
            code: "rel.in_use",
            message: "release: still served by an origin",
            details: { origins: [{ origin: "https://app.acme.com", deployment_id: "dep_live" }] },
          },
          { status: 409 },
        ),
      ),
    );
    await renderAt("/releases/rel_1");

    await pick("Revoke release");
    const dialog = await screen.findByRole("alertdialog", { name: "Revoke release?" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Revoke release" }));
    expect(
      await screen.findByRole("alertdialog", { name: "Release cannot be revoked" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Release revoked")).not.toBeInTheDocument();
    // The screen was stale, so it reads the release and its deployments again.
    await waitFor(() => expect(reads).toBe(2));
  });

  it("offers a first deploy, and no rollback, while the primary origins never served it", async () => {
    servePointers();
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () => HttpResponse.json(release())),
      http.get(PROJECT_URL, () => HttpResponse.json(ORIGINS_PROJECT)),
    );
    await renderAt("/releases/rel_1");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for rel_1" }));
    expect(await screen.findByRole("menuitem", { name: "Deploy" })).toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: "Roll back" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("menuitem", { name: "Deploy" }));
    expect(await screen.findByRole("dialog", { name: "Deploy release" })).toBeInTheDocument();
  });

  it("rolls back to this release's superseded deployment from the header", async () => {
    servePointers();
    let posted: { deploymentId: string; projectId: string | null; body: unknown } | undefined;
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () => HttpResponse.json(release())),
      http.get(PROJECT_URL, () => HttpResponse.json(ORIGINS_PROJECT)),
      http.get(DEPLOYMENTS_URL, () =>
        HttpResponse.json({
          deployments: [
            deployment("dep_live", { release_id: "rel_2" }),
            deployment("dep_mine", { status: "inactive", deployed_at: "2026-10-01T09:00:00Z" }),
          ],
        }),
      ),
      http.post(
        `${API}/projects/:projectId/deployments/:id/rollback`,
        async ({ request, params }) => {
          posted = {
            deploymentId: String(params.id),
            projectId: projectOf(request.url),
            body: await request.json(),
          };
          return HttpResponse.json(
            deployment("dep_new", { metadata: { reason: "rollback", rollback_to: "dep_mine" } }),
            { status: 201 },
          );
        },
      ),
    );
    await renderAt("/releases/rel_1");

    await pick("Roll back");
    const drawer = await screen.findByRole("dialog", { name: "Roll back deployment" });
    const inDrawer = within(drawer);
    // What the origins serve now, and this release's own deployment chosen.
    expect(await inDrawer.findByText("rel_2")).toBeInTheDocument();
    const choice = inDrawer.getByRole("radio", {
      name: `rel_1, deployed ${formatDateTime("2026-10-01T09:00:00Z")}`,
    });
    expect(choice).toBeChecked();
    expect(inDrawer.getByText(formatDateTime("2026-10-01T09:00:00Z"))).toBeInTheDocument();
    await userEvent.type(inDrawer.getByLabelText("Message"), "phone_number broke sign-up");
    await userEvent.click(inDrawer.getByRole("button", { name: "Roll back deployment" }));

    expect(await screen.findByText("Deployment rolled back")).toBeInTheDocument();
    expect(posted).toEqual({
      deploymentId: "dep_mine",
      projectId: "proj_test",
      body: { message: "phone_number broke sign-up", expected_deployment_id: "dep_live" },
    });
    expect(screen.queryByRole("dialog", { name: "Roll back deployment" })).not.toBeInTheDocument();
  });

  it("offers no actions on a revoked release", async () => {
    servePointers();
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () =>
        HttpResponse.json(release({ revoked_at: "2026-10-01T00:00:00Z" })),
      ),
    );
    await renderAt("/releases/rel_1");

    expect(await screen.findByRole("heading", { name: "rel_1" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Actions for rel_1" })).not.toBeInTheDocument();
  });
});

describe("redeploy", () => {
  it("redeploys this release from the header, with the drawer's own copy", async () => {
    servePointers();
    let posted: unknown;
    server.use(
      http.get(`${API}/projects/:projectId/releases/rel_1`, () => HttpResponse.json(release())),
      http.get(PROJECT_URL, () =>
        HttpResponse.json({
          id: "proj_test",
          name: "Test project",
          origins: [{ pattern: "https://app.acme.com", kind: "primary" }],
          created_at: CREATED_AT,
          updated_at: CREATED_AT,
        }),
      ),
      http.get(DEPLOYMENTS_URL, () => HttpResponse.json({ deployments: [deployment("dep_live")] })),
      http.post(DEPLOYMENTS_URL, async ({ request }) => {
        posted = await request.json();
        // The origins serve it already: the server writes nothing.
        return HttpResponse.json(deployment("dep_live"), { status: 200 });
      }),
    );
    await renderAt("/releases/rel_1");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for rel_1" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Redeploy" }));
    const drawer = await screen.findByRole("dialog", { name: "Redeploy release" });
    const inDrawer = within(drawer);
    expect(inDrawer.getByRole("combobox", { name: "Release" })).toHaveTextContent("rel_1");
    await inDrawer.findByRole("link", { name: "https://app.acme.com" });
    await userEvent.click(inDrawer.getByRole("button", { name: "Redeploy release" }));

    // Nothing changed, and the drawer says so instead of claiming a redeploy.
    expect(await screen.findByText(ALREADY_LIVE_MESSAGE)).toBeInTheDocument();
    expect(screen.queryByText("Release redeployed")).not.toBeInTheDocument();
    expect(posted).toEqual({
      release_id: "rel_1",
      targets: "primary",
      expected_deployment_id: "dep_live",
    });
  });
});

describe("release OAuth", () => {
  /** The row under Release content: the label's parent is the row. */
  async function oauthRow() {
    return (await screen.findByText("OAuth authorization server")).parentElement;
  }

  it("says Disabled for a release that pins no OAuth settings", async () => {
    server.use(http.get(`${RELEASES_URL}/rel_1`, () => HttpResponse.json(release())));
    servePointers();
    await renderAt("/releases/rel_1");

    expect(await oauthRow()).toHaveTextContent("OAuth authorization serverDisabled");
  });

  it("reads the pinned switch without opening its document", async () => {
    server.use(
      http.get(`${RELEASES_URL}/rel_1`, () =>
        HttpResponse.json(
          release({
            pointers: [{ kind: "oauth", handle: "default", revision_id: "oauthset_1" }],
          }),
        ),
      ),
      http.get(`${API}/projects/:projectId/oauth_settings/oauthset_1`, () =>
        HttpResponse.json({ id: "oauthset_1", created_at: CREATED_AT, oauth: { enabled: true } }),
      ),
    );
    serveDeployments();
    await renderAt("/releases/rel_1");

    expect(await oauthRow()).toHaveTextContent("OAuth authorization serverEnabled");
    expect(document.querySelector("pre")).toBeNull();
  });
});
