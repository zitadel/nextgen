import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ALREADY_LIVE_MESSAGE } from "@/features/deployments/components/deploy-sheet";
import { formatDateTime } from "@/lib/date";
import { _setRuntimeForTesting } from "@/runtime/runtime";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { expectPinnedMenu } from "@/test/pinned-menu";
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
const DEPLOYMENTS_URL = `${API}/projects/:projectId/deployments`;
const RELEASES_URL = `${API}/projects/:projectId/releases`;
const PROJECT_URL = `${API}/projects/proj_test`;

const DEPLOYED_AT = "2026-10-02T14:52:00Z";

/** One entry of `GET /deployments`: a live primary deployment unless told otherwise. */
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

/** `GET /deployments`: the project's history, newest first. */
function serveDeployments(history: unknown[] = []) {
  server.use(
    http.get(DEPLOYMENTS_URL, ({ request }) => HttpResponse.json(liveOrAll(request, history))),
  );
}

/** `GET /deployments?live=true` answers the live deployments only, as the server does. */
function liveOrAll(request: Request, history: unknown[]) {
  const live = new URL(request.url).searchParams.get("live") === "true";
  return {
    deployments: live
      ? history.filter((entry) => (entry as { status: string }).status === "live")
      : history,
  };
}

/** One entry of `GET /releases`. */
function releaseSummary(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    project_id: "proj_test",
    content_hash: `sha256:${"0".repeat(64)}`,
    metadata: {
      message: "Add phone_number to human-user",
      git_sha: null,
      git_dirty: false,
      created_at: DEPLOYED_AT,
      created_by: null,
      created_by_type: "service",
    },
    revoked_at: null,
    ...overrides,
  };
}

/** `GET /projects/{id}`, with the origins the drawer lists. */
function serveProject(origins: { pattern: string; kind: string }[]) {
  server.use(
    http.get(PROJECT_URL, () =>
      HttpResponse.json({
        id: "proj_test",
        name: "Test project",
        origins,
        created_at: DEPLOYED_AT,
        updated_at: DEPLOYED_AT,
      }),
    ),
  );
}

/**
 * `GET /releases/{id}` for a release a test does not stub: it pins nothing, so
 * its OAuth authorization server is off. The drawers read it to say so.
 */
beforeEach(() =>
  server.use(
    http.get(`${RELEASES_URL}/:releaseId`, ({ params }) =>
      HttpResponse.json({ ...releaseSummary(String(params.releaseId)), pointers: [] }),
    ),
  ),
);

async function renderAt(path: string) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(path)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("deployments list", () => {
  it("shows the empty state when the project has no deployments", async () => {
    serveDeployments();
    await renderAt("/deployments");

    expect(await screen.findByRole("heading", { name: "Deployments" })).toBeInTheDocument();
    expect(screen.getByText("This project has no deployments.")).toBeInTheDocument();
  });

  it("lists each deployment with its release, targets, state and time", async () => {
    const preview = deployment("dep_2", {
      release_id: "rel_2",
      kind: "preview",
      targets: [{ origin: "https://acme-k3x9v2.vercel.app" }],
      deployed_at: "2026-10-03T09:00:00Z",
    });
    serveDeployments([preview, deployment("dep_1", { status: "inactive" })]);
    await renderAt("/deployments");

    const rows = await screen.findAllByRole("row");
    // The header row, then the two deployments, newest first.
    expect(rows).toHaveLength(3);
    const [, firstRow, secondRow] = rows as [HTMLElement, HTMLElement, HTMLElement];

    const first = within(firstRow);
    expect(first.getByRole("link", { name: "rel_2" })).toHaveAttribute(
      "href",
      scopedPath("/releases/rel_2"),
    );
    // Rests hidden and shows on the row's hover, as in every list.
    expect(first.getByRole("button", { name: "Copy release ID rel_2" })).toHaveClass(
      "opacity-0",
      "group-hover:opacity-100",
    );
    // The origins are counted, with the kind under the count.
    expect(first.getByRole("button", { name: "1 origin" })).toBeInTheDocument();
    expect(first.getByText("Preview")).toBeInTheDocument();
    expect(first.getByText("Live")).toBeInTheDocument();

    const second = within(secondRow);
    expect(second.getByRole("link", { name: "rel_1" })).toBeInTheDocument();
    expect(second.getByText("Primary")).toBeInTheDocument();
    expect(second.getByText("Inactive")).toBeInTheDocument();
    // Older than a day: the calendar date, not "ago".
    expect(second.getByText(formatDateTime(DEPLOYED_AT))).toBeInTheDocument();

    expectPinnedMenu(
      screen.getByRole("columnheader", { name: "Actions" }),
      first.getByRole("button", { name: "Actions for dep_2" }),
    );
  });

  it("counts the origins and lists them on demand, each opening and copying", async () => {
    serveDeployments([deployment("dep_1")]);
    await renderAt("/deployments");

    const trigger = await screen.findByRole("button", { name: "2 origins" });
    expect(screen.queryByText("https://www.acme.com")).not.toBeInTheDocument();
    await userEvent.click(trigger);
    const first = await screen.findByRole("link", { name: "https://app.acme.com" });
    expect(first).toHaveAttribute("href", "https://app.acme.com");
    expect(first).toHaveAttribute("target", "_blank");
    expect(screen.getByRole("link", { name: "https://www.acme.com" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy https://www.acme.com" })).toBeInTheDocument();
  });

  it("scopes the read to the selected project", async () => {
    const seen: string[] = [];
    server.use(
      http.get(DEPLOYMENTS_URL, ({ request }) => {
        seen.push(projectOf(request.url) ?? "");
        return HttpResponse.json({ deployments: [] });
      }),
    );
    await renderAt("/deployments");
    await screen.findByText("This project has no deployments.");
    expect(seen).not.toHaveLength(0);
    expect(new Set(seen)).toEqual(new Set(["proj_test"]));
  });

  it("leaves a refused read to the route's error state", async () => {
    // The loader error is expected here; silence React's error-boundary dump
    // and the router's route-match warning so passing runs stay quiet.
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      server.use(
        http.get(DEPLOYMENTS_URL, () =>
          HttpResponse.json({ code: "forbidden", message: "No access" }, { status: 403 }),
        ),
      );
      await renderAt("/deployments");

      expect(await screen.findByRole("heading", { name: "No access" })).toBeInTheDocument();
      expect(screen.queryByText("This project has no deployments.")).not.toBeInTheDocument();
    } finally {
      errorSpy.mockRestore();
      warnSpy.mockRestore();
    }
  });
});

describe("new deployment", () => {
  const ORIGINS = [
    { pattern: "https://app.acme.com", kind: "primary" },
    { pattern: "https://*.preview.acme.com", kind: "preview" },
  ];

  it("deploys a picked release to the primary origins and lists the record", async () => {
    // `rel_3` is live on the primary origins; it can be picked again.
    const history: unknown[] = [deployment("dep_live", { release_id: "rel_3" })];
    let posted: { projectId: string | null; body: unknown } | undefined;
    serveDeployments(history);
    serveProject(ORIGINS);
    server.use(
      http.get(RELEASES_URL, () =>
        HttpResponse.json({
          releases: [
            releaseSummary("rel_3"),
            releaseSummary("rel_2"),
            releaseSummary("rel_1", { revoked_at: "2026-10-01T00:00:00Z" }),
          ],
        }),
      ),
      http.post(DEPLOYMENTS_URL, async ({ request }) => {
        posted = {
          projectId: projectOf(request.url),
          body: await request.json(),
        };
        history.unshift(deployment("dep_new", { release_id: "rel_2" }));
        return HttpResponse.json(deployment("dep_new", { release_id: "rel_2" }), { status: 201 });
      }),
    );
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "New deployment" }));
    const drawer = await screen.findByRole("dialog", { name: "Deploy release" });
    const inDrawer = within(drawer);
    // The card lists the primary origins only: that is what `primary` resolves to.
    expect(await inDrawer.findByRole("link", { name: "https://app.acme.com" })).toHaveAttribute(
      "href",
      "https://app.acme.com",
    );
    expect(inDrawer.queryByText("https://*.preview.acme.com")).not.toBeInTheDocument();
    expect(inDrawer.getByRole("radio", { name: /Primary/ })).toBeChecked();

    const submit = inDrawer.getByRole("button", { name: "Deploy release" });
    expect(submit).toBeDisabled();

    // The picker hides the revoked release and keeps the one the origins serve.
    await userEvent.click(inDrawer.getByRole("combobox", { name: "Release" }));
    const listbox = await screen.findByRole("listbox");
    expect(within(listbox).queryByRole("option", { name: "rel_1" })).not.toBeInTheDocument();
    expect(within(listbox).getByRole("option", { name: "rel_3" })).toBeInTheDocument();
    await userEvent.click(within(listbox).getByRole("option", { name: "rel_2" }));
    await userEvent.type(inDrawer.getByLabelText("Message"), "Ship it");
    await userEvent.click(submit);

    expect(await screen.findByText("Release deployed")).toBeInTheDocument();
    expect(posted).toEqual({
      projectId: "proj_test",
      body: {
        release_id: "rel_2",
        targets: "primary",
        message: "Ship it",
        expected_deployment_id: "dep_live",
      },
    });
    // The drawer closes and the list reads again, so the record is a row.
    expect(screen.queryByRole("dialog", { name: "Deploy release" })).not.toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "rel_2" })).toBeInTheDocument();
  });

  it("says so when the picked release was already live and nothing was written", async () => {
    const live = deployment("dep_live", { release_id: "rel_2" });
    serveDeployments([live]);
    serveProject(ORIGINS);
    let posted: unknown;
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_2")] })),
      http.post(DEPLOYMENTS_URL, async ({ request }) => {
        posted = await request.json();
        // The origins serve it with the same values: the server writes nothing.
        return HttpResponse.json(live, { status: 200 });
      }),
    );
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "New deployment" }));
    const drawer = await screen.findByRole("dialog", { name: "Deploy release" });
    const inDrawer = within(drawer);
    await userEvent.click(await inDrawer.findByRole("combobox", { name: "Release" }));
    await userEvent.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "rel_2" }),
    );
    await userEvent.click(inDrawer.getByRole("button", { name: "Deploy release" }));

    expect(await screen.findByText(ALREADY_LIVE_MESSAGE)).toBeInTheDocument();
    expect(screen.queryByText("Release deployed")).not.toBeInTheDocument();
    expect(posted).toEqual({
      release_id: "rel_2",
      targets: "primary",
      expected_deployment_id: "dep_live",
    });
    expect(screen.queryByRole("dialog", { name: "Deploy release" })).not.toBeInTheDocument();
  });

  it("says so when the project has no release", async () => {
    serveDeployments();
    serveProject(ORIGINS);
    server.use(http.get(RELEASES_URL, () => HttpResponse.json({ releases: [] })));
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "New deployment" }));
    const drawer = await screen.findByRole("dialog", { name: "Deploy release" });
    expect(
      await within(drawer).findByText("This project has no release to deploy."),
    ).toBeInTheDocument();
    expect(within(drawer).getByRole("combobox", { name: "Release" })).toBeDisabled();
    expect(within(drawer).getByRole("button", { name: "Deploy release" })).toBeDisabled();
  });

  it("will not deploy to a project with no primary origin", async () => {
    serveDeployments();
    serveProject([{ pattern: "https://*.preview.acme.com", kind: "preview" }]);
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_2")] })),
    );
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "New deployment" }));
    const drawer = await screen.findByRole("dialog", { name: "Deploy release" });
    expect(
      await within(drawer).findByText("This project has no primary origin."),
    ).toBeInTheDocument();
    await userEvent.click(within(drawer).getByRole("combobox", { name: "Release" }));
    await userEvent.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "rel_2" }),
    );
    expect(within(drawer).getByRole("button", { name: "Deploy release" })).toBeDisabled();
  });

  it("shows the server's refusal in the drawer", async () => {
    serveDeployments();
    serveProject(ORIGINS);
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_2")] })),
      http.post(DEPLOYMENTS_URL, () =>
        HttpResponse.json(
          { code: "dep.variables_missing", message: "Variable API_URL has no primary value." },
          { status: 400 },
        ),
      ),
    );
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "New deployment" }));
    const drawer = await screen.findByRole("dialog", { name: "Deploy release" });
    await within(drawer).findByRole("link", { name: "https://app.acme.com" });
    await userEvent.click(within(drawer).getByRole("combobox", { name: "Release" }));
    await userEvent.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "rel_2" }),
    );
    await userEvent.click(within(drawer).getByRole("button", { name: "Deploy release" }));

    expect(
      await within(drawer).findByText("Variable API_URL has no primary value."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Release deployed")).not.toBeInTheDocument();
  });
});

describe("rollback from a row", () => {
  /** Opens the row's menu and picks `item`. */
  async function pick(rowId: string, item: string) {
    await userEvent.click(await screen.findByRole("button", { name: `Actions for ${rowId}` }));
    await userEvent.click(await screen.findByRole("menuitem", { name: item }));
  }

  it("knows the live release when its row is not on the page", async () => {
    // The page holds a superseded primary row of the live release and no live
    // primary row: previews newer than it fill the page.
    const page = [
      deployment("dep_preview", { kind: "preview", release_id: "rel_1" }),
      deployment("dep_same", { release_id: "rel_2", status: "inactive" }),
    ];
    server.use(
      http.get(DEPLOYMENTS_URL, ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.get("live") === "true"
            ? { deployments: [deployment("dep_live", { release_id: "rel_2" })] }
            : { deployments: page },
        ),
      ),
    );
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_same" }));
    expect(await screen.findByRole("menuitem", { name: "View release" })).toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: "Roll back" })).not.toBeInTheDocument();
  });

  it("rolls back to a superseded deployment, naming the live one", async () => {
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    const history = [
      deployment("dep_live", { release_id: "rel_2" }),
      deployment("dep_old", { status: "inactive" }),
      // Of the live release: rolling back to it changes nothing, so it is no choice.
      deployment("dep_same", { release_id: "rel_2", status: "inactive" }),
    ];
    let posted: { deploymentId: string; body: unknown } | undefined;
    server.use(
      http.get(DEPLOYMENTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        // The page and the live read both carry each release.
        expect(params.getAll("expand")).toEqual(["release"]);
        return HttpResponse.json(liveOrAll(request, history));
      }),
      http.post(DEPLOYMENTS_URL.replace(/$/, "/:id/rollback"), async ({ request, params }) => {
        posted = { deploymentId: String(params.id), body: await request.json() };
        history.unshift(
          deployment("dep_new", { metadata: { reason: "rollback", rollback_to: "dep_old" } }),
        );
        history[1] = deployment("dep_live", { release_id: "rel_2", status: "inactive" });
        return HttpResponse.json(history[0], { status: 201 });
      }),
    );
    await renderAt("/deployments");

    // The live release's own earlier deployment offers no rollback.
    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_same" }));
    expect(await screen.findByRole("menuitem", { name: "View release" })).toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: "Roll back" })).not.toBeInTheDocument();
    await userEvent.keyboard("{Escape}");

    await pick("dep_old", "Roll back");
    const drawer = await screen.findByRole("dialog", { name: "Roll back deployment" });
    const inDrawer = within(drawer);
    expect(
      await inDrawer.findByRole("radio", {
        name: `rel_1, deployed ${formatDateTime(DEPLOYED_AT)}`,
      }),
    ).toBeChecked();
    expect(inDrawer.queryByRole("radio", { name: /rel_2/ })).not.toBeInTheDocument();
    await userEvent.click(inDrawer.getByRole("button", { name: "Roll back deployment" }));

    expect(await screen.findByText("Deployment rolled back")).toBeInTheDocument();
    expect(posted).toEqual({
      deploymentId: "dep_old",
      body: { expected_deployment_id: "dep_live" },
    });
    // The list reads again: the rollback is the newest row.
    const rows = await screen.findAllByRole("row");
    expect(rows[1]).toHaveTextContent("rel_1");
  });

  it("offers the live release on other origins, as rolling back to it restores them", async () => {
    serveProject([
      { pattern: "https://app.acme.com", kind: "primary" },
      { pattern: "https://new.acme.com", kind: "primary" },
    ]);
    serveDeployments([
      deployment("dep_live", {
        release_id: "rel_2",
        targets: [{ origin: "https://app.acme.com" }, { origin: "https://new.acme.com" }],
      }),
      deployment("dep_narrow", {
        release_id: "rel_2",
        status: "inactive",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    await renderAt("/deployments");

    await pick("dep_narrow", "Roll back");
    const drawer = await screen.findByRole("dialog", { name: "Roll back deployment" });

    expect(
      await within(drawer).findByRole("radio", {
        name: `rel_2, deployed ${formatDateTime(DEPLOYED_AT)}`,
      }),
    ).toBeChecked();
  });

  it("names a listed origin the restored deployment leaves out", async () => {
    serveProject([
      { pattern: "https://app.acme.com", kind: "primary" },
      { pattern: "https://new.acme.com", kind: "primary" },
    ]);
    serveDeployments([
      deployment("dep_live", {
        release_id: "rel_2",
        targets: [{ origin: "https://app.acme.com" }, { origin: "https://new.acme.com" }],
      }),
      deployment("dep_old", { status: "inactive" }),
    ]);
    await renderAt("/deployments");

    await pick("dep_old", "Roll back");
    const drawer = await screen.findByRole("dialog", { name: "Roll back deployment" });

    expect(
      await within(drawer).findByText(
        "https://new.acme.com is not part of the restored deployment and will refuse sign-in until the next deploy.",
      ),
    ).toBeInTheDocument();
  });

  it("names a listed origin the restored deployment serves again", async () => {
    serveProject([
      { pattern: "https://app.acme.com", kind: "primary" },
      { pattern: "https://new.acme.com", kind: "primary" },
    ]);
    serveDeployments([
      deployment("dep_live", {
        release_id: "rel_2",
        targets: [{ origin: "https://app.acme.com" }],
      }),
      deployment("dep_old", {
        status: "inactive",
        targets: [{ origin: "https://app.acme.com" }, { origin: "https://new.acme.com" }],
      }),
    ]);
    await renderAt("/deployments");

    await pick("dep_old", "Roll back");
    const drawer = await screen.findByRole("dialog", { name: "Roll back deployment" });

    expect(
      await within(drawer).findByText("https://new.acme.com will serve this release again."),
    ).toBeInTheDocument();
  });

  it("opens the choice of what to go back to from the live row", async () => {
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      deployment("dep_live", { release_id: "rel_2" }),
      deployment("dep_old", { status: "inactive" }),
    ]);
    await renderAt("/deployments");

    await pick("dep_live", "Roll back");
    const drawer = await screen.findByRole("dialog", { name: "Roll back deployment" });
    const inDrawer = within(drawer);
    expect(
      await inDrawer.findByRole("radio", {
        name: `rel_1, deployed ${formatDateTime(DEPLOYED_AT)}`,
      }),
    ).not.toBeChecked();
    expect(inDrawer.getByRole("button", { name: "Roll back deployment" })).toBeDisabled();
  });

  it("offers no rollback on a preview or on a revoked release", async () => {
    serveDeployments([
      deployment("dep_preview", { kind: "preview", status: "inactive" }),
      deployment("dep_revoked", {
        status: "inactive",
        release: releaseSummary("rel_1", { revoked_at: "2026-10-01T00:00:00Z", pointers: [] }),
      }),
    ]);
    await renderAt("/deployments");

    for (const id of ["dep_preview", "dep_revoked"]) {
      await userEvent.click(await screen.findByRole("button", { name: `Actions for ${id}` }));
      expect(await screen.findByRole("menuitem", { name: "View release" })).toBeInTheDocument();
      expect(screen.queryByRole("menuitem", { name: "Roll back" })).not.toBeInTheDocument();
      await userEvent.keyboard("{Escape}");
    }
  });
});

describe("redeploy from a row", () => {
  it("redeploys the row's release to the primary origins", async () => {
    serveDeployments([deployment("dep_old", { status: "inactive" })]);
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    let posted: unknown;
    server.use(
      http.post(DEPLOYMENTS_URL, async ({ request }) => {
        posted = await request.json();
        return HttpResponse.json(deployment("dep_new"), { status: 201 });
      }),
    );
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Redeploy" }));
    const drawer = await screen.findByRole("dialog", { name: "Redeploy release" });
    const inDrawer = within(drawer);
    expect(inDrawer.getByRole("combobox", { name: "Release" })).toHaveTextContent("rel_1");
    await inDrawer.findByRole("link", { name: "https://app.acme.com" });
    await userEvent.type(inDrawer.getByLabelText("Message"), "Again");
    await userEvent.click(inDrawer.getByRole("button", { name: "Redeploy release" }));

    expect(await screen.findByText("Release redeployed")).toBeInTheDocument();
    expect(posted).toEqual({ release_id: "rel_1", targets: "primary", message: "Again" });
  });

  it("offers no redeploy on a preview row", async () => {
    serveDeployments([deployment("dep_preview", { kind: "preview" })]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_preview" }));
    expect(await screen.findByRole("menuitem", { name: "View release" })).toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: "Redeploy" })).not.toBeInTheDocument();
  });
});

describe("OAuth in the drawers", () => {
  const OAUTH_ON = "oauth_on";
  const OAUTH_OFF = "oauth_off";
  const SERVER_NOTE =
    "OAuth is disabled on this server. The release setting will take effect when OAuth is enabled on the server.";

  // The server runs its OAuth authorization server unless a test says otherwise.
  beforeEach(() => _setRuntimeForTesting({ mode: "standalone", oauth_enabled: true }));

  /**
   * A release as `GET /releases/{id}` and `expand=release` carry it: `rel_on`
   * pins OAuth settings that turn the server on, `rel_off` ones that turn it
   * off; any other release pins none.
   */
  function oauthRelease(id: string) {
    const revision = ({ rel_on: OAUTH_ON, rel_off: OAUTH_OFF } as Record<string, string>)[id];
    return {
      ...releaseSummary(id),
      pointers: revision ? [{ kind: "oauth", handle: "default", revision_id: revision }] : [],
    };
  }

  /** A deployment of `release_id`, with the release embedded as the reads ask for it. */
  function oauthDeployment(
    id: string,
    overrides: Record<string, unknown> & { release_id: string },
  ) {
    return deployment(id, { ...overrides, release: oauthRelease(overrides.release_id) });
  }

  function serveOAuthReleases() {
    server.use(
      http.get(`${RELEASES_URL}/:releaseId`, ({ params }) =>
        HttpResponse.json(oauthRelease(String(params.releaseId))),
      ),
      http.get(`${API}/projects/:projectId/oauth_settings/:id`, ({ params }) =>
        HttpResponse.json({
          id: params.id,
          created_at: DEPLOYED_AT,
          oauth: { enabled: params.id === OAUTH_ON },
        }),
      ),
    );
  }

  async function openDeploy(releaseId: string) {
    await userEvent.click(await screen.findByRole("button", { name: "New deployment" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Deploy release" }));
    await userEvent.click(await drawer.findByRole("combobox", { name: "Release" }));
    await userEvent.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: releaseId }),
    );
    return drawer;
  }

  it("says the picked release turns OAuth off and names the origins that stop being issuers", async () => {
    serveOAuthReleases();
    serveProject([
      { pattern: "https://app.acme.com", kind: "primary" },
      { pattern: "https://www.acme.com", kind: "primary" },
    ]);
    serveDeployments([oauthDeployment("dep_live", { release_id: "rel_on" })]);
    server.use(
      http.get(RELEASES_URL, () =>
        HttpResponse.json({ releases: [releaseSummary("rel_on"), releaseSummary("rel_off")] }),
      ),
    );
    await renderAt("/deployments");

    const drawer = await openDeploy("rel_off");
    expect(await drawer.findByText("Disabled")).toBeInTheDocument();
    const alert = within(await drawer.findByRole("alert"));
    expect(alert.getByText("OAuth sign-in will stop")).toBeInTheDocument();
    expect(alert.getByText("https://app.acme.com")).toBeInTheDocument();
    expect(alert.getByText("https://www.acme.com")).toBeInTheDocument();
    expect(
      alert.getByText(
        "This release has OAuth disabled. Applications will no longer be able to start new OAuth sign-ins on these origins:",
      ),
    ).toBeInTheDocument();
  });

  it("holds the deploy until both the chosen and the live release's OAuth are read", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    const answer: Record<string, () => void> = {};
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_off")] })),
      http.get(`${API}/projects/:projectId/oauth_settings/:id`, async ({ params }) => {
        const id = String(params.id);
        await new Promise<void>((resolve) => {
          answer[id] = resolve;
        });
        return HttpResponse.json({
          id,
          created_at: DEPLOYED_AT,
          oauth: { enabled: id === OAUTH_ON },
        });
      }),
    );
    await renderAt("/deployments");

    const drawer = await openDeploy("rel_off");
    const submit = drawer.getByRole("button", { name: "Deploy release" });
    expect(await drawer.findByText("Checking status…")).toBeInTheDocument();
    expect(submit).toBeDisabled();

    // The chosen release alone does not say which issuers the deploy ends.
    await waitFor(() => expect(answer[OAUTH_OFF]).toBeDefined());
    answer[OAUTH_OFF]?.();
    await waitFor(() => expect(answer[OAUTH_ON]).toBeDefined());
    expect(drawer.getByText("Checking status…")).toBeInTheDocument();
    expect(submit).toBeDisabled();

    answer[OAUTH_ON]?.();
    expect(await drawer.findByText("OAuth sign-in will stop")).toBeInTheDocument();
    expect(drawer.getByText("Disabled")).toBeInTheDocument();
    expect(submit).toBeEnabled();
  });

  it("keeps checking a pinned release while the live deployment is unread", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    const live = oauthDeployment("dep_live", {
      release_id: "rel_on",
      targets: [{ origin: "https://app.acme.com" }],
    });
    serveDeployments([live]);
    await renderAt("/deployments");
    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_live" }));
    let answer: (() => void) | undefined;
    let releaseRead = false;
    server.use(
      http.get(DEPLOYMENTS_URL, async ({ request }) => {
        await new Promise<void>((resolve) => {
          answer = resolve;
        });
        return HttpResponse.json(liveOrAll(request, [live]));
      }),
      http.get(`${API}/projects/:projectId/oauth_settings/:id`, ({ params }) => {
        releaseRead = true;
        return HttpResponse.json({
          id: params.id,
          created_at: DEPLOYED_AT,
          oauth: { enabled: true },
        });
      }),
    );
    await userEvent.click(await screen.findByRole("menuitem", { name: "Redeploy" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Redeploy release" }));

    await waitFor(() => expect(releaseRead && answer !== undefined).toBe(true));
    expect(await drawer.findByText("Checking status…")).toBeInTheDocument();
    await expect(drawer.findByText("Enabled", undefined, { timeout: 200 })).rejects.toThrow();

    answer?.();
    expect(await drawer.findByText("Enabled")).toBeInTheDocument();
  });

  it("checks again when another release is picked", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([]);
    server.use(
      http.get(RELEASES_URL, () =>
        HttpResponse.json({ releases: [releaseSummary("rel_on"), releaseSummary("rel_off")] }),
      ),
    );
    await renderAt("/deployments");
    const drawer = await openDeploy("rel_on");
    expect(await drawer.findByText("Enabled")).toBeInTheDocument();

    let answer: (() => void) | undefined;
    server.use(
      http.get(`${API}/projects/:projectId/oauth_settings/:id`, async ({ params }) => {
        await new Promise<void>((resolve) => {
          answer = resolve;
        });
        return HttpResponse.json({
          id: params.id,
          created_at: DEPLOYED_AT,
          oauth: { enabled: false },
        });
      }),
    );
    await userEvent.click(drawer.getByRole("combobox", { name: "Release" }));
    await userEvent.click(await screen.findByRole("option", { name: "rel_off" }));
    const submit = drawer.getByRole("button", { name: "Deploy release" });
    expect(await drawer.findByText("Checking status…")).toBeInTheDocument();
    expect(submit).toBeDisabled();

    await waitFor(() => expect(answer).toBeDefined());
    answer?.();
    expect(await drawer.findByText("Disabled")).toBeInTheDocument();
    expect(submit).toBeEnabled();
  });

  it("says Unknown, warns about nothing and deploys when the settings cannot be read", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_off")] })),
      http.get(`${API}/projects/:projectId/oauth_settings/:id`, () =>
        HttpResponse.json({ code: "internal", message: "down" }, { status: 500 }),
      ),
    );
    await renderAt("/deployments");

    const drawer = await openDeploy("rel_off");
    expect(await drawer.findByText("Unknown")).toBeInTheDocument();
    expect(drawer.queryByRole("alert")).not.toBeInTheDocument();
    expect(drawer.getByRole("button", { name: "Deploy release" })).toBeEnabled();
  });

  it("holds the rollback until both the restored and the live release's OAuth are read", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }],
      }),
      oauthDeployment("dep_old", { release_id: "rel_off", status: "inactive" }),
    ]);
    const answer: Record<string, () => void> = {};
    server.use(
      http.get(`${API}/projects/:projectId/oauth_settings/:id`, async ({ params }) => {
        const id = String(params.id);
        await new Promise<void>((resolve) => {
          answer[id] = resolve;
        });
        return HttpResponse.json({
          id,
          created_at: DEPLOYED_AT,
          oauth: { enabled: id === OAUTH_ON },
        });
      }),
    );
    await renderAt("/deployments");
    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Roll back deployment" }));
    const submit = drawer.getByRole("button", { name: "Roll back deployment" });
    await waitFor(() => expect(answer[OAUTH_OFF] && answer[OAUTH_ON]).toBeDefined());
    answer[OAUTH_OFF]?.();
    expect(await drawer.findByText("Checking status…")).toBeInTheDocument();
    expect(submit).toBeDisabled();

    answer[OAUTH_ON]?.();
    expect(await drawer.findByText("OAuth sign-in will stop")).toBeInTheDocument();
    expect(submit).toBeEnabled();
  });

  it("says the picked release keeps OAuth on, with no warning", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_on")] })),
    );
    await renderAt("/deployments");

    const drawer = await openDeploy("rel_on");
    expect(await drawer.findByText("Enabled")).toBeInTheDocument();
    expect(drawer.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("says the restored release has OAuth off and why each issuer stops", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }],
      }),
      oauthDeployment("dep_old", { release_id: "rel_off", status: "inactive" }),
    ]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Roll back deployment" }));
    expect(await drawer.findByText("Disabled")).toBeInTheDocument();
    const alert = within(await drawer.findByRole("alert"));
    expect(
      alert.getByText(
        "The restored release has OAuth disabled. Applications will no longer be able to start new OAuth sign-ins on this origin:",
      ),
    ).toBeInTheDocument();
    expect(alert.getByText("https://app.acme.com")).toBeInTheDocument();
  });

  it("names an issuer the earlier deployment did not include", async () => {
    serveOAuthReleases();
    serveProject([
      { pattern: "https://app.acme.com", kind: "primary" },
      { pattern: "https://new.acme.com", kind: "primary" },
    ]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }, { origin: "https://new.acme.com" }],
      }),
      oauthDeployment("dep_old", {
        release_id: "rel_on",
        status: "inactive",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Roll back deployment" }));
    const alert = within(await drawer.findByRole("alert"));
    expect(
      alert.getByText(
        "This origin is not part of the restored deployment and will refuse sign-in until the next deploy. Applications will no longer be able to start new OAuth sign-ins on it:",
      ),
    ).toBeInTheDocument();
    expect(alert.getByText("https://new.acme.com")).toBeInTheDocument();
    expect(alert.queryByText("https://app.acme.com")).not.toBeInTheDocument();
    // The warning carries the origin, so the note does not repeat it.
    expect(drawer.getAllByText(/not part of the restored deployment/)).toHaveLength(1);
  });

  it("gives each reason its own origins when the restored release also has OAuth disabled", async () => {
    serveOAuthReleases();
    serveProject([
      { pattern: "https://app.acme.com", kind: "primary" },
      { pattern: "https://new.acme.com", kind: "primary" },
    ]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }, { origin: "https://new.acme.com" }],
      }),
      oauthDeployment("dep_old", {
        release_id: "rel_off",
        status: "inactive",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Roll back deployment" }));
    const alert = within(await drawer.findByRole("alert"));
    const [off, dropped] = alert.getAllByRole("list");
    expect(off).toHaveTextContent(/^https:\/\/app\.acme\.com$/);
    expect(dropped).toHaveTextContent(/^https:\/\/new\.acme\.com$/);
  });

  it("names several issuers the earlier deployment did not include", async () => {
    serveOAuthReleases();
    const origins = ["https://app.acme.com", "https://new.acme.com", "https://next.acme.com"];
    serveProject(origins.map((pattern) => ({ pattern, kind: "primary" })));
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: origins.map((origin) => ({ origin })),
      }),
      oauthDeployment("dep_old", {
        release_id: "rel_on",
        status: "inactive",
        targets: [{ origin: "https://app.acme.com" }],
      }),
    ]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const alert = within(await screen.findByRole("alert"));
    expect(
      alert.getByText(
        "These origins are not part of the restored deployment and will refuse sign-in until the next deploy. Applications will no longer be able to start new OAuth sign-ins on them:",
      ),
    ).toBeInTheDocument();
    expect(alert.getAllByRole("listitem").map((item) => item.textContent)).toEqual(
      origins.slice(1),
    );
  });

  it("offers a superseded deployment to a rollback under that name", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", { release_id: "rel_on" }),
      oauthDeployment("dep_old", { release_id: "rel_off", status: "inactive" }),
    ]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Roll back deployment" }));
    const choice = (await drawer.findByRole("radio", { name: /rel_off/ })).closest("label");
    expect(choice).toHaveTextContent("Superseded");
  });

  it("leaves out an origin the live deployment froze that is no longer primary", async () => {
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([
      oauthDeployment("dep_live", {
        release_id: "rel_on",
        targets: [{ origin: "https://app.acme.com" }, { origin: "https://old.acme.com" }],
      }),
      oauthDeployment("dep_old", { release_id: "rel_off", status: "inactive" }),
    ]);
    await renderAt("/deployments");

    await userEvent.click(await screen.findByRole("button", { name: "Actions for dep_old" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "Roll back" }));
    const drawer = within(await screen.findByRole("dialog", { name: "Roll back deployment" }));
    const alert = within(await drawer.findByRole("alert"));
    expect(alert.getByText("https://app.acme.com")).toBeInTheDocument();
    expect(alert.queryByText("https://old.acme.com")).not.toBeInTheDocument();
  });

  it("says a release with OAuth on is off on a server without OAuth, and warns about nothing", async () => {
    _setRuntimeForTesting({ mode: "standalone", oauth_enabled: false });
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([oauthDeployment("dep_live", { release_id: "rel_on" })]);
    server.use(
      http.get(RELEASES_URL, () =>
        HttpResponse.json({ releases: [releaseSummary("rel_on"), releaseSummary("rel_off")] }),
      ),
    );
    await renderAt("/deployments");

    const drawer = await openDeploy("rel_on");
    expect(await drawer.findByText("Enabled")).toBeInTheDocument();
    expect(drawer.getByText(SERVER_NOTE)).toBeInTheDocument();

    // Turning it off loses no issuer: none answers on this server now.
    await userEvent.click(await drawer.findByRole("combobox", { name: "Release" }));
    await userEvent.click(
      within(await screen.findByRole("listbox")).getByRole("option", { name: "rel_off" }),
    );
    expect(await drawer.findByText("Disabled")).toBeInTheDocument();
    expect(drawer.queryByText(SERVER_NOTE)).not.toBeInTheDocument();
    expect(drawer.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("names no origin on the platform project, whose issuer is the server's own", async () => {
    _setRuntimeForTesting({
      mode: "standalone",
      console_project_id: "proj_test",
      platform_project_id: "proj_test",
      oauth_enabled: true,
    });
    serveOAuthReleases();
    serveProject([{ pattern: "https://app.acme.com", kind: "primary" }]);
    serveDeployments([oauthDeployment("dep_live", { release_id: "rel_on" })]);
    server.use(
      http.get(RELEASES_URL, () => HttpResponse.json({ releases: [releaseSummary("rel_off")] })),
    );
    await renderAt("/deployments");

    // On whatever the release pins, since the server's own setting decides.
    const drawer = await openDeploy("rel_off");
    expect(await drawer.findByText("Enabled")).toBeInTheDocument();
    expect(drawer.queryByRole("alert")).not.toBeInTheDocument();
  });
});
