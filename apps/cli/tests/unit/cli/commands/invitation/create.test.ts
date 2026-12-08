import { rm } from "node:fs/promises";

import { HttpResponse, http } from "msw";
import type { SetupServer } from "msw/node";
import { afterEach, describe, expect, vi } from "vitest";

import InvitationCreate from "@/cli/commands/invitation/create";
import { it } from "@tests/fixtures";
import { parseFlag } from "@tests/helpers/inputs";
import { answering } from "@tests/helpers/keyboard";
import { aProjectDirectory } from "@tests/helpers/platform-project";
import { parseJson, runCliForTest, runCommand } from "@tests/helpers/run-cli";
import { asTerminal } from "@tests/fixtures/terminal";
import { rejectionOf } from "@tests/helpers/thrown-value";

const INVITATION = "inv_01JCQK5R7T9V1X3Z5B7D9F1H3J";

/** One character past the longest name the API stores. */
const TOO_LONG = "x".repeat(201);

/** 200 characters that are 400 UTF-16 units: within the API's limit. */
const WIDE = "😀".repeat(200);

const USER = "user_01JCQK5R7T9V1X3Z5B7D9F1H3J";

describe("invitation create", () => {
  describe("with --name", () => {
    it("takes a name, trimmed", async () => {
      await expect(parseFlag(InvitationCreate.flags.name, "  John Doe ", "name")).resolves.toBe(
        "John Doe",
      );
    });

    it("counts characters, not UTF-16 units, against the limit", async () => {
      await expect(parseFlag(InvitationCreate.flags.name, WIDE, "name")).resolves.toBe(WIDE);
    });

    it.each([
      ["a blank", "   "],
      ["a name over 200 characters", TOO_LONG],
    ])("refuses %s, saying how long a name may be", async (_, value) => {
      await expect(parseFlag(InvitationCreate.flags.name, value, "name")).rejects.toMatchObject({
        code: "E_VALIDATION",
        hint: "Pass a name of 1 to 200 characters, or leave --name out.",
      });
    });
  });

  describe("with --user", () => {
    it("takes a user id, trimmed", async () => {
      await expect(parseFlag(InvitationCreate.flags.user, ` ${USER} `, "user")).resolves.toBe(USER);
    });

    it("refuses a blank user id", async () => {
      await expect(parseFlag(InvitationCreate.flags.user, "   ", "user")).rejects.toMatchObject({
        code: "E_VALIDATION",
      });
    });
  });

  describe("with --replaces", () => {
    it("takes an invitation id, trimmed", async () => {
      await expect(
        parseFlag(InvitationCreate.flags.replaces, ` ${INVITATION}\n`, "replaces"),
      ).resolves.toBe(INVITATION);
    });

    it.each([
      ["a blank", "   "],
      ["a space inside", "inv_has space"],
    ])("refuses %s, saying where to list invitations", async (_, value) => {
      await expect(
        parseFlag(InvitationCreate.flags.replaces, value, "replaces"),
      ).rejects.toMatchObject({
        code: "E_VALIDATION",
        hint: "Find one with `zitadel invitation list`.",
      });
    });
  });
});

/** The server the command is pointed at, which the test's msw server answers. */
const SERVER = "https://api.zitadel.example";

/** An invitation as the API answers a read of one, in the status a test needs. */
function stored(
  status: "pending" | "accepted",
  relation: "viewer" | "editor" | "admin" = "viewer",
) {
  return {
    id: INVITATION,
    project_id: "proj_unit",
    type: "project_member",
    project_member: { relation },
    metadata: { name: "John Doe" },
    status,
    created_at: "2026-11-10T10:00:00Z",
    expires_at: "2026-11-13T10:00:00Z",
    journey_id: "journey_1",
  };
}

/** A pending user_activation invitation as the API answers a read of one. */
function storedActivation(userId: string = USER) {
  return {
    id: INVITATION,
    project_id: "proj_unit",
    type: "user_activation",
    user_activation: { user_id: userId },
    status: "pending",
    created_at: "2026-11-10T10:00:00Z",
    expires_at: "2026-11-13T10:00:00Z",
    journey_id: "journey_1",
  };
}

/** The create requests the server received. */
const posted: unknown[] = [];

/** Answers a read of {@link INVITATION} in `status`, and records every create. */
function answeringReads(
  server: SetupServer,
  status: "pending" | "accepted",
  relation: "viewer" | "editor" | "admin" = "viewer",
): void {
  posted.length = 0;
  server.use(
    http.get(`${SERVER}/api/v1/invitations/:id`, () => {
      return HttpResponse.json(stored(status, relation));
    }),
    http.post(`${SERVER}/api/v1/invitations`, async ({ request }) => {
      posted.push(await request.json());
      return HttpResponse.json(
        { ...stored("pending", relation), link: "https://x/#token=t" },
        { status: 201 },
      );
    }),
  );
}

/** Answers a read of a pending user_activation invitation, and records creates. */
function answeringActivationReads(server: SetupServer, userId: string = USER): void {
  posted.length = 0;
  server.use(
    http.get(`${SERVER}/api/v1/invitations/:id`, () => {
      return HttpResponse.json(storedActivation(userId));
    }),
    http.post(`${SERVER}/api/v1/invitations`, async ({ request }) => {
      posted.push(await request.json());
      return HttpResponse.json(
        { ...storedActivation(userId), link: "https://x/#token=t" },
        { status: 201 },
      );
    }),
  );
}

/** A project directory the command reads its credentials from. */
async function anApp(dirs: string[]): Promise<string> {
  const cwd = await aProjectDirectory("zitadel-invitation-create-", {
    id: "proj_unit",
    secret: "sk_unit",
  });
  dirs.push(cwd);
  return cwd;
}

const dirs: string[] = [];

afterEach(async () => {
  for (const dir of dirs.splice(0)) {
    await rm(dir, { recursive: true, force: true });
  }
});

describe("invitation create, run by a person", () => {
  it("asks who it is for, which role, then whether to create, in that order", async ({
    server,
  }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    const talk = answering("John Doe", "editor", false);

    await asTerminal(() => {
      return runCommand(InvitationCreate, "invitation:create", ["--cwd", cwd, "--server", SERVER]);
    });

    expect(talk.asked()).toHaveLength(3);
    expect(talk.asked()[0]).toBe("Who is this invitation for?");
    expect(talk.asked()[1]).toBe("Which role should whoever accepts receive on the project?");
    // The confirm names the typed invitee and chosen role. A Ctrl-U the
    // keyboard helper sends to clear a text field can linger in the drawn
    // frame, so match the confirm rather than requiring a byte-identical string.
    expect(talk.asked()[2]).toMatch(/Create an invitation for .*John Doe as editor\?$/);
  });

  it("creates nothing when the person says no", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    answering("John Doe", "editor", false);

    await asTerminal(() => {
      return runCommand(InvitationCreate, "invitation:create", ["--cwd", cwd, "--server", SERVER]);
    });

    expect(posted).toEqual([]);
  });

  it("refuses an accepted --replaces before asking anything", async ({ server }) => {
    answeringReads(server, "accepted");
    const cwd = await anApp(dirs);
    const talk = answering();

    await rejectionOf(() => {
      return asTerminal(() => {
        return runCommand(InvitationCreate, "invitation:create", [
          "--replaces",
          INVITATION,
          "--cwd",
          cwd,
          "--server",
          SERVER,
        ]);
      });
    });

    expect(talk.asked()).toEqual([]);
  });

  it("asks no name for a replacement, which keeps the original's", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    const talk = answering("viewer", false);

    await asTerminal(() => {
      return runCommand(InvitationCreate, "invitation:create", [
        "--replaces",
        INVITATION,
        "--cwd",
        cwd,
        "--server",
        SERVER,
      ]);
    });

    expect(talk.asked()).toEqual([
      "Which role should whoever accepts receive on the project?",
      `Create an invitation for John Doe as viewer, replacing ${INVITATION}?`,
    ]);
  });

  it("preselects the original relation when replacing interactively", async ({ server }) => {
    answeringReads(server, "pending", "editor");
    const cwd = await anApp(dirs);
    const talk = answering("editor", false);

    await asTerminal(() => {
      return runCommand(InvitationCreate, "invitation:create", [
        "--replaces",
        INVITATION,
        "--cwd",
        cwd,
        "--server",
        SERVER,
      ]);
    });

    const plain = talk.plain();
    const relationAsk = plain.indexOf("Which role should whoever accepts");
    expect(relationAsk).toBeGreaterThanOrEqual(0);
    expect(plain.slice(relationAsk).match(/●\s+(\w+)/)?.[1]).toBe("editor");
    expect(talk.asked()[1]).toMatch(/as editor, replacing/);
  });
});

describe("invitation create --dry-run", () => {
  it("sends no create", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    await runCliForTest([
      "invitation",
      "create",
      "--relation",
      "viewer",
      "--dry-run",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(posted).toEqual([]);
  });

  it("refuses an accepted --replaces, as the real run does", async ({ server }) => {
    answeringReads(server, "accepted");
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--relation",
      "viewer",
      "--replaces",
      INVITATION,
      "--dry-run",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
  });
});

/** The warning a person reads under the link. */
const SHOWN_ONCE = "This link is shown only once. Copy it now.";

describe("invitation create's output", () => {
  it.for([
    { invitation: "a new invitation", extra: [] },
    { invitation: "a replacement", extra: ["--replaces", INVITATION] },
  ])("says the link of $invitation is shown only once", async ({ extra }, { server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--relation",
      "viewer",
      ...extra,
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(result.stdout).toContain(SHOWN_ONCE);
  });

  it("leaves the warning out of --json", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--relation",
      "viewer",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(result.stdout).not.toContain(SHOWN_ONCE);
  });
});

/** Watches the product events the command sends. */
function trackedEvents() {
  return vi.spyOn(
    InvitationCreate.prototype as unknown as { trackEvent: (...args: unknown[]) => void },
    "trackEvent",
  );
}

/** Runs a create that asks nothing, with `extra` flags. */
function create(cwd: string, ...extra: string[]): Promise<unknown> {
  return runCommand(InvitationCreate, "invitation:create", [
    "--relation",
    "viewer",
    ...extra,
    "--json",
    "--cwd",
    cwd,
    "--server",
    SERVER,
  ]);
}

describe("invitation create incompatible flags", () => {
  it("refuses --replaces of a user_activation with --relation on a dry run", async ({ server }) => {
    answeringActivationReads(server);
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--replaces",
      INVITATION,
      "--relation",
      "admin",
      "--dry-run",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
    expect(posted).toEqual([]);
  });

  it("refuses --type project_member with --user on create and dry-run", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    for (const extra of [[], ["--dry-run"]] as const) {
      const result = await runCliForTest([
        "invitation",
        "create",
        "--type",
        "project_member",
        "--user",
        USER,
        ...extra,
        "--json",
        "--cwd",
        cwd,
        "--server",
        SERVER,
      ]);

      expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
    }
    expect(posted).toEqual([]);
  });

  it("refuses --type user_activation with --name", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--type",
      "user_activation",
      "--user",
      USER,
      "--name",
      "Someone",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    // `--user` and `--name` are exclusive at the flag layer.
    expect(parseJson(result.stdout)).toMatchObject({ code: expect.any(String) });
    expect(posted).toEqual([]);
  });

  it("refuses --replaces of project_member with --type user_activation", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--replaces",
      INVITATION,
      "--type",
      "user_activation",
      "--user",
      USER,
      "--dry-run",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
    expect(posted).toEqual([]);
  });

  it("refuses --replaces of user_activation with --type project_member", async ({ server }) => {
    answeringActivationReads(server);
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--replaces",
      INVITATION,
      "--type",
      "project_member",
      "--relation",
      "viewer",
      "--dry-run",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
    expect(posted).toEqual([]);
  });

  it("refuses --replaces of user_activation with a different --user", async ({ server }) => {
    answeringActivationReads(server);
    const cwd = await anApp(dirs);
    const other = "user_01KABCDEFGHJKLMNPQRSTVWXYZ0";

    const result = await runCliForTest([
      "invitation",
      "create",
      "--replaces",
      INVITATION,
      "--user",
      other,
      "--dry-run",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
    expect(posted).toEqual([]);
  });

  it("allows --replaces of user_activation with the same --user", async ({ server }) => {
    answeringActivationReads(server);
    server.use(
      http.post(`${SERVER}/api/v1/invitations`, async ({ request }) => {
        posted.push(await request.json());
        return HttpResponse.json(
          { ...storedActivation(), link: "https://x/#token=t" },
          { status: 201 },
        );
      }),
    );
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--replaces",
      INVITATION,
      "--user",
      USER,
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ status: "ok" });
    expect(posted).toEqual([
      {
        type: "user_activation",
        user_activation: { user_id: USER },
        replaces_invitation_id: INVITATION,
      },
    ]);
  });
});

describe("invitation create --type user_activation", () => {
  it("posts a user_activation body and reports the activation line", async ({ server }) => {
    answeringReads(server, "pending");
    server.use(
      http.post(`${SERVER}/api/v1/invitations`, async ({ request }) => {
        posted.push(await request.json());
        return HttpResponse.json(
          {
            id: INVITATION,
            project_id: "proj_unit",
            type: "user_activation",
            user_activation: { user_id: USER },
            status: "pending",
            created_at: "2026-11-10T10:00:00Z",
            expires_at: "2026-11-13T10:00:00Z",
            journey_id: "journey_1",
            link: "https://app.example/login?purpose=invite#token=t",
          },
          { status: 201 },
        );
      }),
    );
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--type",
      "user_activation",
      "--user",
      USER,
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(posted).toEqual([{ type: "user_activation", user_activation: { user_id: USER } }]);
    expect(result.stdout).toContain("Whoever opens it can set a password or passkey");
    expect(result.stdout).toContain(SHOWN_ONCE);
  });

  it("refuses user_activation without --user when non-interactive", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      "--type",
      "user_activation",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toMatchObject({ code: "E_VALIDATION" });
    expect(posted).toEqual([]);
  });
});

describe("invitation create's invitation_created event", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("is sent once the API creates the invitation, with its role and journey", async ({
    server,
  }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    const sent = trackedEvents();

    await create(cwd);

    expect(sent).toHaveBeenCalledExactlyOnceWith("invitation_created", {
      role: "project_viewer",
      invitation_journey_id: "journey_1",
    });
  });

  it("is sent once for a replacement too", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    const sent = trackedEvents();

    await create(cwd, "--replaces", INVITATION);

    expect(posted).toHaveLength(1);
    expect(sent).toHaveBeenCalledExactlyOnceWith("invitation_created", {
      role: "project_viewer",
      invitation_journey_id: "journey_1",
    });
  });

  it("is not sent when the create fails", async ({ server }) => {
    answeringReads(server, "pending");
    server.use(
      http.post(`${SERVER}/api/v1/invitations`, () => {
        return HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 });
      }),
    );
    const cwd = await anApp(dirs);
    const sent = trackedEvents();

    await rejectionOf(() => {
      return create(cwd);
    });

    expect(sent).not.toHaveBeenCalled();
  });

  it("is not sent on a dry run", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    const sent = trackedEvents();

    await create(cwd, "--dry-run");

    expect(posted).toEqual([]);
    expect(sent).not.toHaveBeenCalled();
  });

  it("is not sent when the person says no", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);
    const sent = trackedEvents();
    const talk = answering("John Doe", "editor", false);

    await asTerminal(() => {
      return runCommand(InvitationCreate, "invitation:create", ["--cwd", cwd, "--server", SERVER]);
    });

    expect(talk.asked()).toHaveLength(3);
    expect(sent).not.toHaveBeenCalled();
  });
});
