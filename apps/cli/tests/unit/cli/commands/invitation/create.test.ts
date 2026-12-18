import { rm } from "node:fs/promises";

import { HttpResponse, http } from "msw";
import type { SetupServer } from "msw/node";
import { afterEach, describe, expect, vi } from "vitest";

import type { ErrorEnvelope, JsonEnvelope } from "@/cli/core/types";
import InvitationCreate from "@/cli/commands/invitation/create";
import { ZitadelError } from "@/lib/errors";
import { it } from "@tests/fixtures";
import { parseFlag } from "@tests/helpers/inputs";
import { answering } from "@tests/helpers/keyboard";
import { aProjectDirectory } from "@tests/helpers/platform-project";
import {
  cliVersion,
  expectedPublicCliCommand,
  parseJson,
  runCliForTest,
  runCommand,
} from "@tests/helpers/run-cli";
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
      const refusal = await rejectionOf(() => {
        return parseFlag(InvitationCreate.flags.user, "   ", "user");
      });

      expect(refusal).toBeInstanceOf(ZitadelError);
      expect(refusal).toMatchObject({
        code: "E_VALIDATION",
        message: "Invalid --user: it was given an empty value",
        hint: "Pass a user id from `zitadel user list` or `zitadel user create`.",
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

/**
 * The confirm question after the name prompt. The keyboard helper clears a
 * text field with Ctrl-U before typing, and the drawn frame keeps that key as
 * the four characters `\x15` ahead of the name.
 */
const CREATE_CONFIRM_FOR_JOHN_AS_EDITOR = "Create an invitation for \\x15John Doe as editor?";

/** An invitation as the API answers a read of one, in the status a test needs. */
function stored(
  status: "pending" | "accepted",
  relation: "viewer" | "editor" | "admin" = "viewer",
) {
  return {
    id: INVITATION,
    project_id: "proj_unit",
    type: "project_member",
    project_member: { role: relation },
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
    http.get(`${SERVER}/api/v1/projects/:projectId/invitations/:id`, () => {
      return HttpResponse.json(stored(status, relation));
    }),
    http.post(`${SERVER}/api/v1/projects/:projectId/invitations`, async ({ request }) => {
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
    http.get(`${SERVER}/api/v1/projects/:projectId/invitations/:id`, () => {
      return HttpResponse.json(storedActivation(userId));
    }),
    http.post(`${SERVER}/api/v1/projects/:projectId/invitations`, async ({ request }) => {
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

    expect(talk.asked()).toEqual([
      "Who is this invitation for?",
      "Which role should whoever accepts receive on the project?",
      CREATE_CONFIRM_FOR_JOHN_AS_EDITOR,
    ]);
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
      "--role",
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
      "--role",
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
      "--role",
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
      "--role",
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
    "--role",
    "viewer",
    ...extra,
    "--json",
    "--cwd",
    cwd,
    "--server",
    SERVER,
  ]);
}

/** Meta every invitation:create JSON envelope carries for this suite's server. */
const CREATE_META = {
  cli_version: cliVersion.version,
  command: "invitation:create",
  source: SERVER,
} as const;

/** Help follow-up every create refusal suggests. */
const CREATE_HELP = expectedPublicCliCommand("invitation create --help");

/** A create refusal envelope with the given message and optional hint. */
function createRefusal(message: string, hint?: string): ErrorEnvelope {
  return {
    status: "error",
    ...CREATE_META,
    code: "E_VALIDATION",
    message,
    ...(hint === undefined ? {} : { hint }),
    next_commands: [CREATE_HELP],
  };
}

/** Another user id, for a replacement that must keep the original. */
const OTHER_USER = "user_01KABCDEFGHJKLMNPQRSTVWXYZ0";

describe("invitation create incompatible flags", () => {
  it.for([
    {
      claim: "refuses --replaces of a user_activation with --role",
      original: "activation" as const,
      flags: ["--replaces", INVITATION, "--role", "admin", "--dry-run"],
      message: "A user-activation invitation cannot take --role or --name",
      hint: "Leave --role and --name out. A replacement keeps the original's type and user.",
    },
    {
      claim: "refuses --type project_member with --user",
      original: "member" as const,
      flags: ["--type", "project_member", "--user", USER],
      message: "A project-member invitation cannot take --user",
      hint: "Leave --user out.",
    },
    {
      claim: "refuses --type project_member with --user on a dry run",
      original: "member" as const,
      flags: ["--type", "project_member", "--user", USER, "--dry-run"],
      message: "A project-member invitation cannot take --user",
      hint: "Leave --user out.",
    },
    {
      claim: "refuses --type user_activation with --name",
      original: "member" as const,
      flags: ["--type", "user_activation", "--user", USER, "--name", "Someone"],
      message: `--name=Someone cannot also be provided when using --user; --user=${USER} cannot also be provided when using --name`,
    },
    {
      claim: "refuses --replaces of project_member with --type user_activation",
      original: "member" as const,
      flags: ["--replaces", INVITATION, "--type", "user_activation", "--user", USER, "--dry-run"],
      message: `${INVITATION} is a project_member invitation; a replacement must keep that type`,
      hint: "Leave --type out; a replacement keeps the original's type. Create a new invitation instead of replacing when the type should change.",
    },
    {
      claim: "refuses --replaces of user_activation with --type project_member",
      original: "activation" as const,
      flags: [
        "--replaces",
        INVITATION,
        "--type",
        "project_member",
        "--role",
        "viewer",
        "--dry-run",
      ],
      message: `${INVITATION} is a user_activation invitation; a replacement must keep that type`,
      hint: "Leave --type out; a replacement keeps the original's type. Create a new invitation instead of replacing when the type should change.",
    },
    {
      claim: "refuses --replaces of user_activation with a different --user",
      original: "activation" as const,
      flags: ["--replaces", INVITATION, "--user", OTHER_USER, "--dry-run"],
      message: `${INVITATION} invites ${USER} to activate; a replacement must keep that user`,
      hint: `Leave --user out, or pass --user ${USER}. Create a new invitation for a different user.`,
    },
  ])("$claim", async ({ original, flags, message, hint }, { server }) => {
    if (original === "activation") {
      answeringActivationReads(server);
    } else {
      answeringReads(server, "pending");
    }
    const cwd = await anApp(dirs);

    const result = await runCliForTest([
      "invitation",
      "create",
      ...flags,
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(parseJson(result.stdout)).toEqual(createRefusal(message, hint));
  });

  it("posts nothing when --role is given on a user-activation replace", async ({ server }) => {
    answeringActivationReads(server);
    const cwd = await anApp(dirs);

    await runCliForTest([
      "invitation",
      "create",
      "--replaces",
      INVITATION,
      "--role",
      "admin",
      "--json",
      "--cwd",
      cwd,
      "--server",
      SERVER,
    ]);

    expect(posted).toEqual([]);
  });

  it("reports a user-activation replacement that keeps the same --user", async ({ server }) => {
    answeringActivationReads(server);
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

    const expected: JsonEnvelope = {
      ...CREATE_META,
      status: "ok",
      data: {
        title: `Created ${INVITATION}`,
        ...storedActivation(),
        link: "https://x/#token=t",
        next_commands: [
          expectedPublicCliCommand(
            `invitation list --status pending --server ${SERVER} --cwd ${cwd}`,
          ),
        ],
      },
      warnings: [],
    };
    expect(parseJson(result.stdout)).toEqual(expected);
  });

  it("posts a user-activation replacement that keeps the same --user", async ({ server }) => {
    answeringActivationReads(server);
    const cwd = await anApp(dirs);

    await runCliForTest([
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
      http.post(`${SERVER}/api/v1/projects/:projectId/invitations`, async ({ request }) => {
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

    expect(parseJson(result.stdout)).toEqual(
      createRefusal("A user-activation invitation needs --user", "Pass --user with the user id."),
    );
  });

  it("posts nothing when user_activation is missing --user", async ({ server }) => {
    answeringReads(server, "pending");
    const cwd = await anApp(dirs);

    await runCliForTest([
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
      http.post(`${SERVER}/api/v1/projects/:projectId/invitations`, () => {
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
