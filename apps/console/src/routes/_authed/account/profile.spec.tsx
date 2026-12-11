import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { consoleSessionProject } from "@/auth/session";
import { avatarVars } from "@/components/user-avatar";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "../../../router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return {
    ...actual,
    fetchSession: vi.fn(async () => makeTestSession()),
    consoleSessionProject: vi.fn(actual.consoleSessionProject),
  };
});

const ME_URL = "http://localhost/api/v1/users/me";
const SCHEMA_URL = "*/api/v1/users/me/schema";
const PASSKEYS_URL = "*/api/v1/users/me/passkeys";
const PASSWORD_URL = "*/api/v1/users/me/password";
const LINKS_URL = "*/api/v1/users/me/identity_links";
const CONSENTS_URL = "*/api/v1/users/me/consents";
const TOKENS_URL = "*/api/v1/users/me/personal_access_tokens";

/** The shipped default: email only, nothing designated for display. */
const DEFAULT_SCHEMA = {
  "x-identifier": "email",
  required: ["email"],
  properties: { email: { type: "string", format: "email" } },
};

/** The platform project's: the default plus an optional name shown as `display`. */
const PLATFORM_SCHEMA = {
  ...DEFAULT_SCHEMA,
  "x-display": ["name"],
  properties: { ...DEFAULT_SCHEMA.properties, name: { type: "string" } },
};

function schema(doc: Record<string, unknown>) {
  return http.get(SCHEMA_URL, () => HttpResponse.json({ id: "schema_1", schema: doc }));
}

function me(overrides: Record<string, unknown> = {}) {
  return {
    id: "user_1",
    schema: "schema_1",
    identifier: "maya@example.com",
    attributes: { email: "maya@example.com", givenName: "Maya", familyName: "Patel" },
    ...overrides,
  };
}

async function renderAt(path: string) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(path)] }),
  });
  render(<RouterProvider router={router} />);
}

describe("profile", () => {
  beforeEach(() => {
    server.use(schema(DEFAULT_SCHEMA));
    vi.mocked(consoleSessionProject).mockReturnValue(undefined);
  });

  it("shows the signed-in person's email, disabled", async () => {
    server.use(http.get(ME_URL, () => HttpResponse.json(me())));
    await renderAt("/account");

    expect(await screen.findByRole("heading", { name: "Profile" })).toBeInTheDocument();
    const email = screen.getByLabelText("Email");
    expect(email).toHaveValue("maya@example.com");
    expect(email).toBeDisabled();
  });

  it("shows the email alone, with nothing to save, when the schema names no one", async () => {
    // D16: the default schema designates nothing for display, so no name is
    // offered — the `givenName` it does not declare included — and the one
    // field shown cannot change, so the screen has no Save.
    server.use(http.get(ME_URL, () => HttpResponse.json(me())));
    await renderAt("/account");
    await screen.findByRole("heading", { name: "Profile" });

    expect(screen.getAllByRole("textbox")).toHaveLength(1);
    expect(screen.queryByDisplayValue("Maya")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
  });

  it("says there is no email when the identifier is not one", async () => {
    server.use(
      http.get(ME_URL, () =>
        HttpResponse.json(
          me({
            identifier: "maya",
            identifier_property: "username",
            attributes: { username: "maya" },
          }),
        ),
      ),
    );
    await renderAt("/account");

    const email = await screen.findByLabelText("Email");
    expect(email).toHaveValue("");
    expect(email).toHaveAttribute("placeholder", "No email address");
  });

  it("heads a list of its own, with Settings' pages and no Projects (D93)", async () => {
    server.use(http.get(ME_URL, () => HttpResponse.json(me())));
    await renderAt("/account");
    await screen.findByRole("heading", { name: "Profile" });

    // The account menu opens it, as Vercel's account settings open from the
    // avatar. Its list is the account's: Profile, marked, under a heading
    // that leads back to the project, and no row for Projects.
    const nav = screen.getByRole("navigation", { name: "Settings" });
    expect(within(nav).getByRole("link", { name: "Profile" })).toHaveAttribute(
      "data-active",
      "true",
    );
    expect(
      await within(nav).findByRole("link", { name: /^Account settings: back to / }),
    ).toBeInTheDocument();
    // The bar names the account, and offers no project to switch.
    expect(screen.getAllByText("Account settings")).toHaveLength(2);
    expect(screen.queryByRole("button", { name: /^Switch project/ })).not.toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Projects" })).not.toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Primary" })).not.toBeInTheDocument();
  });

  it("offers the name the schema designates for display, and saves it", async () => {
    let patched: unknown;
    server.use(
      schema(PLATFORM_SCHEMA),
      http.get(ME_URL, () => HttpResponse.json(me({ attributes: { email: "maya@example.com" } }))),
      http.patch(ME_URL, async ({ request }) => {
        patched = await request.json();
        return HttpResponse.json(
          me({ attributes: { email: "maya@example.com", name: "Maya Patel" } }),
        );
      }),
    );
    await renderAt("/account");

    const name = await screen.findByLabelText("Name");
    expect(name).toHaveValue("");
    // Nothing to save until it changes.
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();

    await userEvent.type(name, "  Maya Patel ");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(patched).toEqual({ attributes: { name: "Maya Patel" } }));
  });

  it("deletes the name when it is cleared", async () => {
    let patched: unknown;
    server.use(
      schema(PLATFORM_SCHEMA),
      http.get(ME_URL, () =>
        HttpResponse.json(me({ attributes: { email: "maya@example.com", name: "Maya" } })),
      ),
      http.patch(ME_URL, async ({ request }) => {
        patched = await request.json();
        return HttpResponse.json(me({ attributes: { email: "maya@example.com" } }));
      }),
    );
    await renderAt("/account");

    const name = await screen.findByLabelText("Name");
    expect(name).toHaveValue("Maya");
    await userEvent.clear(name);
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(patched).toEqual({ attributes: { name: null } }));
  });
});

describe("settings profile, generated from the schema", () => {
  it("renders every property the schema declares, the identifier read-only", async () => {
    server.use(
      schema({
        "x-identifier": "username",
        required: ["username"],
        properties: {
          username: { type: "string" },
          companyName: { type: "string", title: "Company" },
          age: { type: "integer" },
        },
      }),
      http.get(ME_URL, () =>
        HttpResponse.json(me({ attributes: { username: "maya", companyName: "Acme", age: 30 } })),
      ),
    );
    await renderAt("/account");

    expect(await screen.findByLabelText("Username")).toBeDisabled();
    expect(screen.getByLabelText("Company")).toHaveValue("Acme");
    // A number is typed as text, as on Add user and user detail
    // (`inputAttributes`): a number input reports text it cannot parse as "".
    expect(screen.getByLabelText("Age")).toHaveAttribute("type", "text");
    expect(screen.getByLabelText("Age")).toHaveValue("30");
    expect(screen.getByLabelText("Company")).toBeEnabled();
  });

  it("sends a half-typed number as typed, never as a deleted attribute", async () => {
    let patched: unknown;
    server.use(
      schema({
        "x-identifier": "username",
        required: ["username"],
        properties: { username: { type: "string" }, age: { type: "integer" } },
      }),
      http.get(ME_URL, () => HttpResponse.json(me({ attributes: { username: "maya", age: 30 } }))),
      http.patch(ME_URL, async ({ request }) => {
        patched = await request.json();
        return HttpResponse.json(me({ attributes: { username: "maya", age: 30 } }));
      }),
    );
    await renderAt("/account");

    const age = await screen.findByLabelText("Age");
    await userEvent.type(age, "-");
    expect(age).toHaveValue("30-");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    // The server explains why "30-" is not an integer; nothing is deleted.
    await waitFor(() => expect(patched).toEqual({ attributes: { age: "30-" } }));
  });

  it("falls back to the record's own identifier when the schema cannot be read", async () => {
    server.use(
      http.get(SCHEMA_URL, () => new HttpResponse(null, { status: 403 })),
      http.get(ME_URL, () =>
        HttpResponse.json(me({ identifier: "maya@example.com", identifier_property: "email" })),
      ),
    );
    await renderAt("/account");

    expect(await screen.findByLabelText("Identifier")).toHaveValue("maya@example.com");
    expect(screen.getAllByRole("textbox")).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
  });

  it("generates the avatar from the identifier, as the footer and the login do", async () => {
    server.use(http.get(ME_URL, () => HttpResponse.json(me({ identifier: "Maya@Example.com" }))));
    await renderAt("/account");

    await screen.findByLabelText("Email");
    const avatars = document.querySelectorAll<HTMLElement>(".zl-avatar");
    const profile = avatars[avatars.length - 1];
    const vars = avatarVars("maya@example.com") as Record<string, string>;
    expect(profile?.style.getPropertyValue("--zl-avatar-from")).toBe(vars["--zl-avatar-from"]);
    expect(profile?.style.getPropertyValue("--zl-avatar-base")).toBe(vars["--zl-avatar-base"]);
  });

  it("keeps what a text input cannot round-trip read-only, whatever the forms can write", async () => {
    // Add user and the user detail edit these through their own controls; the
    // Profile stays a row of text inputs (D16).
    server.use(
      schema({
        "x-identifier": "username",
        required: ["username"],
        properties: {
          username: { type: "string" },
          active: { type: ["boolean", "null"] },
          plan: { type: "string", enum: ["free", "paid"] },
          tags: { type: "array", items: { type: "string" } },
          address: { type: "object", properties: { city: { type: "string" } } },
        },
      }),
      http.get(ME_URL, () =>
        HttpResponse.json(
          me({ attributes: { username: "maya", tags: ["a"], address: { city: "Bern" } } }),
        ),
      ),
    );
    await renderAt("/account");

    expect(await screen.findByLabelText("Username")).toBeDisabled();
    expect(screen.getByLabelText("Active")).toBeDisabled();
    expect(screen.getByLabelText("Tags")).toBeDisabled();
    // An enum stays the text input it was here.
    expect(screen.getByLabelText("Plan")).toBeEnabled();
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    // An object still has no row.
    expect(screen.queryByLabelText("City")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Address")).not.toBeInTheDocument();
  });

  it("saves a composed number as a number, as its own type says", async () => {
    let patched: unknown;
    server.use(
      schema({
        "x-identifier": "username",
        required: ["username"],
        properties: {
          username: { type: "string" },
          seats: { type: "integer", allOf: [{ minimum: 1 }] },
        },
      }),
      http.get(ME_URL, () => HttpResponse.json(me({ attributes: { username: "maya", seats: 1 } }))),
      http.patch(ME_URL, async ({ request }) => {
        patched = await request.json();
        return HttpResponse.json(me({ attributes: { username: "maya", seats: 42 } }));
      }),
    );
    await renderAt("/account");

    const seats = await screen.findByLabelText("Seats");
    expect(seats).toBeEnabled();
    await userEvent.clear(seats);
    await userEvent.type(seats, "42");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(patched).toEqual({ attributes: { seats: 42 } }));
  });

  it("shows a boolean read-only, and saves a name beside a required one", async () => {
    let patched: unknown;
    server.use(
      schema({
        ...PLATFORM_SCHEMA,
        required: ["email", "terms"],
        properties: { ...PLATFORM_SCHEMA.properties, terms: { type: "boolean" } },
      }),
      http.get(ME_URL, () =>
        HttpResponse.json(me({ attributes: { email: "maya@example.com", terms: false } })),
      ),
      http.patch(ME_URL, async ({ request }) => {
        patched = await request.json();
        return HttpResponse.json(me({ attributes: { email: "maya@example.com", terms: false } }));
      }),
    );
    await renderAt("/account");

    const terms = await screen.findByLabelText("Terms");
    expect(terms).toBeDisabled();
    expect(terms).toHaveValue("false");

    await userEvent.type(screen.getByLabelText("Name"), "Maya");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(patched).toEqual({ attributes: { name: "Maya" } }));
  });

  it("lists the person's own password, passkeys and linked accounts", async () => {
    server.use(
      http.get(ME_URL, () => HttpResponse.json(me())),
      http.get(PASSWORD_URL, () => HttpResponse.json({ set_at: "2026-08-01T10:00:00Z" })),
      http.get(PASSKEYS_URL, () =>
        HttpResponse.json({
          passkeys: [{ id: "pk_1", name: "MacBook", created_at: "2026-09-01T10:00:00Z" }],
        }),
      ),
      http.get(LINKS_URL, () =>
        HttpResponse.json({
          identity_links: [
            { id: "link_1", connection_id: "idp_google", created_at: "2026-09-02T10:00:00Z" },
          ],
        }),
      ),
    );
    await renderAt("/account");

    expect(await screen.findByText("MacBook")).toBeInTheDocument();
    expect(screen.getByText(/^Set /)).toBeInTheDocument();
    // The connections are not readable here, so the id names the provider.
    expect(screen.getByText("idp_google")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "idp_google" })).not.toBeInTheDocument();
  });

  it("names a linked account by its provider when the connections can be read", async () => {
    // The connections are read from the console's own project.
    vi.mocked(consoleSessionProject).mockReturnValue({ project_id: "proj_test" });
    server.use(
      http.get(ME_URL, () => HttpResponse.json(me())),
      http.get(LINKS_URL, () =>
        HttpResponse.json({
          identity_links: [
            { id: "link_1", connection_id: "idp_google", created_at: "2026-09-02T10:00:00Z" },
          ],
        }),
      ),
      http.post("*/api/v1/idps/query", () =>
        HttpResponse.json({
          idps: [{ id: "idp_google", definition: { display_name: "Google" } }],
        }),
      ),
    );
    await renderAt("/account");

    expect(await screen.findByText("Google")).toBeInTheDocument();
    expect(screen.queryByText("idp_google")).not.toBeInTheDocument();
    // The profile is the person's own page: the provider is named, not linked.
    expect(screen.queryByRole("link", { name: "Google" })).not.toBeInTheDocument();
  });

  it("says so when the person has no sign-in methods beyond their identifier", async () => {
    server.use(http.get(ME_URL, () => HttpResponse.json(me())));
    await renderAt("/account");

    expect(await screen.findByText("Not set")).toBeInTheDocument();

    expect(await screen.findByText("You have not added a passkey.")).toBeInTheDocument();
    expect(screen.getByText("No identity provider account is linked to you.")).toBeInTheDocument();
  });

  it("keeps the profile when a sign-in method read fails", async () => {
    server.use(
      http.get(ME_URL, () => HttpResponse.json(me())),
      http.get(PASSKEYS_URL, () => HttpResponse.json({ code: "internal" }, { status: 500 })),
    );
    await renderAt("/account");

    expect(await screen.findByRole("heading", { name: "Profile" })).toBeInTheDocument();
    expect(screen.getByText("Could not be loaded")).toBeInTheDocument();
    expect(screen.getByText("No identity provider account is linked to you.")).toBeInTheDocument();
  });
});

describe("connected apps", () => {
  /** A consent as `GET /users/me/consents` lists it. */
  function consent(overrides: Record<string, unknown> = {}) {
    return {
      id: "consent_1",
      client_id: "https://agent.example.com/oauth/client-metadata.json",
      resource: "https://zitadel.example.com/api/v1",
      scopes: ["user.read", "project.read"],
      declined_scopes: [],
      created_at: "2026-11-20T10:00:00Z",
      updated_at: "2026-12-01T10:00:00Z",
      expires_at: "2027-03-01T10:00:00Z",
      ...overrides,
    };
  }

  beforeEach(() => server.use(http.get(ME_URL, () => HttpResponse.json(me()))));

  it("lists each app by the host of its client document, with the scopes granted", async () => {
    server.use(
      http.get(CONSENTS_URL, () =>
        HttpResponse.json({
          consents: [consent(), consent({ id: "consent_2", client_id: "cli", scopes: [] })],
        }),
      ),
    );
    await renderAt("/account");

    const app = await screen.findByText("agent.example.com");
    // The whole document URL is one hover away.
    expect(app).toHaveAttribute("title", "https://agent.example.com/oauth/client-metadata.json");
    expect(screen.getByText("user.read, project.read")).toBeInTheDocument();
    // A client ID that is no URL is shown as it is.
    expect(screen.getByText("cli")).toBeInTheDocument();
    expect(screen.getByText("No scopes")).toBeInTheDocument();
  });

  it("says so when the person allowed no app", async () => {
    await renderAt("/account");

    expect(
      await screen.findByText("You have not allowed any app to act for you."),
    ).toBeInTheDocument();
  });

  it("says the list could not be loaded, and keeps the profile, when the read fails", async () => {
    server.use(
      http.get(CONSENTS_URL, () => HttpResponse.json({ code: "internal" }, { status: 500 })),
    );
    await renderAt("/account");

    expect(await screen.findByRole("heading", { name: "Profile" })).toBeInTheDocument();
    expect(screen.getByText("Could not be loaded")).toBeInTheDocument();
  });

  it("revokes an app after asking: each of its consents and the tokens it created", async () => {
    // One app, allowed for two APIs, that created a personal access token.
    let listed = [
      consent({ id: "consent_2", resource: "https://zitadel.example.com/api/v1/mcp" }),
      consent(),
    ];
    const revoked: string[] = [];
    server.use(
      http.get(CONSENTS_URL, () => HttpResponse.json({ consents: listed })),
      http.get(TOKENS_URL, () =>
        HttpResponse.json({
          personal_access_tokens: revoked.includes("tkn_1")
            ? []
            : [
                {
                  id: "tkn_1",
                  name: "nightly sync",
                  scopes: ["project.read"],
                  created_at: "2026-11-21T10:00:00Z",
                  expires_at: "2099-01-01T10:00:00Z",
                  client_id: consent().client_id,
                },
              ],
        }),
      ),
      http.delete(`${TOKENS_URL}/:tokenId`, ({ params }) => {
        revoked.push(String(params.tokenId));
        return new HttpResponse(null, { status: 204 });
      }),
      http.delete(`${CONSENTS_URL}/:consentId`, ({ params }) => {
        revoked.push(String(params.consentId));
        listed = listed.filter((c) => c.id !== params.consentId);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await renderAt("/account");

    // One row for the app, naming what it holds.
    expect(await screen.findAllByRole("button", { name: "Revoke agent.example.com" })).toHaveLength(
      1,
    );
    expect(screen.getByText("Created 1 personal access token")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Revoke agent.example.com" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText("Revoke agent.example.com?")).toBeInTheDocument();
    expect(within(dialog).getByText(/\(nightly sync\) is revoked with it/)).toBeInTheDocument();
    // Nothing is sent until the person confirms.
    expect(revoked).toEqual([]);

    await userEvent.click(within(dialog).getByRole("button", { name: "Revoke access" }));
    await waitFor(() => expect(revoked).toEqual(["tkn_1", "consent_2", "consent_1"]));
    expect(
      await screen.findByText("You have not allowed any app to act for you."),
    ).toBeInTheDocument();
  });

  it("says when the tokens an app created could not be read", async () => {
    server.use(
      http.get(CONSENTS_URL, () => HttpResponse.json({ consents: [consent()] })),
      http.get(TOKENS_URL, () => HttpResponse.json({ code: "internal" }, { status: 500 })),
    );
    await renderAt("/account");

    await userEvent.click(await screen.findByRole("button", { name: "Revoke agent.example.com" }));
    expect(
      within(await screen.findByRole("alertdialog")).getByText(/any this app created keep working/),
    ).toBeInTheDocument();
  });

  it("keeps the app when the person changes their mind", async () => {
    let revoked = false;
    server.use(
      http.get(CONSENTS_URL, () => HttpResponse.json({ consents: [consent()] })),
      http.delete(`${CONSENTS_URL}/:consentId`, () => {
        revoked = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await renderAt("/account");

    await userEvent.click(await screen.findByRole("button", { name: "Revoke agent.example.com" }));
    await userEvent.click(await screen.findByRole("button", { name: "Keep access" }));

    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(revoked).toBe(false);
    expect(screen.getByText("agent.example.com")).toBeInTheDocument();
  });
});
