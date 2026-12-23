import { expect, test } from "@playwright/test";

import {
  APP_ORIGIN,
  call,
  deployLoginWithUser,
  expectStatus,
  misdirectedTo,
  type Person,
  poll,
  signInEndUser,
  signInPerson,
  unique,
} from "../support/api";
import { zitadel } from "../support/cli";
import { rootCredentials, stack, startService, stopService } from "../support/stack";

/**
 * The cells prototype end to end (ADR 103): the platform with its built-in
 * eu1 and the remote cell us1 behind the router, as deploy/cells's Compose
 * stack runs them. Each test is one scenario and makes its own projects; the
 * root of the stack's bootstrap (its personal team's default residency us1,
 * its PAT) is the signed-in person unless a test says otherwise.
 */

const projectPath = (id: string) => `/api/v1/projects/${id}`;

/** A us1 cell's cache keeps the platform's answer about a credential this long (cphttp.AnswerFor). */
const ANSWER_FOR_MS = 10_000;

let pat: string;
let root: Person;
let rootTeam: string;

test.beforeAll(async () => {
  const credentials = await rootCredentials();
  pat = credentials.pat;
  root = await signInPerson(credentials);
  const { body } = expectStatus(
    await call(stack.router, "GET", "/api/v1/platform/users/me/teams", { session: root }),
    200,
  );
  const personal = body.teams.find((team: { personal?: boolean }) => team.personal);
  expect(personal, "the root has a personal team (the bootstrap's)").toBeTruthy();
  rootTeam = personal.id;
});

/** Creates a project through the router with the root's PAT in the cell `residency` names. */
async function createHeld(residency: "eu1" | "us1"): Promise<{ id: string; secret: string }> {
  const created = expectStatus(
    await call(stack.router, "POST", `/api/v1/projects?residency=${residency}`, {
      bearer: pat,
      // A primary origin, for a deployment its end users sign in at.
      body: {
        name: unique(`e2e ${residency}`),
        origins: [{ pattern: APP_ORIGIN, kind: "primary" }],
      },
    }),
    201,
  );
  expect(created.body.id, created.describe).toMatch(new RegExp(`^proj_${residency}_`));
  expect(created.body.claimed, created.describe).toBe(true);
  return { id: created.body.id, secret: created.body.project_secret };
}

/** Creates a project anonymously through the router, in us1 by the client's region or in eu1. */
async function createAnonymous(
  region?: "us",
  extra: Record<string, unknown> = {},
): Promise<{ id: string; secret: string; preview: string; body: Record<string, unknown> }> {
  const created = expectStatus(
    await call(stack.router, "POST", "/api/v1/projects", {
      body: { name: unique("e2e anonymous"), ...extra },
      headers: region ? { "x-client-region": region } : {},
    }),
    201,
  );
  expect(created.body.id, created.describe).toMatch(region ? /^proj_us1_/ : /^proj_eu1_/);
  return {
    id: created.body.id,
    secret: created.body.project_secret,
    preview: created.body.preview_secret,
    body: created.body,
  };
}

/** A person of the platform with no role on it, made by the root and signed in as the console signs in. */
async function createPerson(): Promise<{ id: string; session: Person }> {
  const { body: schemas } = expectStatus(
    await call(stack.router, "GET", "/api/v1/platform/schemas", { session: root }),
    200,
  );
  const login = {
    email: `${unique("person").replace(" ", "-")}@example.com`,
    password: `Pw!${crypto.randomUUID()}`,
  };
  const { id } = expectStatus(
    await call(stack.router, "POST", "/api/v1/platform/users", {
      session: root,
      body: { schema: schemas.schemas[0].id, attributes: { email: login.email } },
    }),
    201,
  ).body;
  expectStatus(
    await call(stack.router, "PUT", `/api/v1/platform/users/${id}/password`, {
      session: root,
      body: { password: login.password },
    }),
    204,
  );
  return { id, session: await signInPerson(login) };
}

/** A team of the platform whose projects go to `residency` by default, with no members. */
async function createTeam(residency: "eu1" | "us1"): Promise<{ id: string; name: string }> {
  const name = unique(`${residency} Admins`);
  const { id } = expectStatus(
    await call(stack.router, "POST", "/api/v1/platform/teams", { session: root, body: { name } }),
    201,
  ).body;
  expectStatus(
    await call(stack.router, "PATCH", `/api/v1/platform/teams/${id}`, {
      session: root,
      body: { default_residency: residency },
    }),
    200,
  );
  return { id, name };
}

/** Makes a person a member of a team, with `role` in it. */
async function joinTeam(team: string, user: string, role: "admin" | "viewer"): Promise<void> {
  const memberships = `/api/v1/platform/teams/${team}/memberships`;
  expectStatus(
    await call(stack.router, "POST", memberships, { session: root, body: { user_id: user } }),
    201,
  );
  expectStatus(
    await call(stack.router, "PUT", `${memberships}/${user}/role`, {
      session: root,
      body: { role },
    }),
    200,
  );
}

/** A personal access token of the person `session` signs in, for an hour. */
async function mintToken(session: Person, scopes: string[]): Promise<string> {
  const { body: minted } = expectStatus(
    await call(stack.router, "POST", "/api/v1/platform/users/me/personal_access_tokens", {
      session,
      body: {
        name: unique("e2e token"),
        scopes,
        expires_at: new Date(Date.now() + 3_600_000).toISOString(),
      },
    }),
    201,
  );
  return minted.token;
}

test("an anonymous create lands in us1, a signed-in person claims it, and the platform lists it as theirs", async () => {
  const project = await createAnonymous("us");
  expect(project.body.claimed).toBe(false);
  expect(project.body.claim_deadline, "an unclaimed project answers its deadline").toEqual(
    expect.any(String),
  );

  const listed = async () =>
    expectStatus(
      await call(stack.router, "GET", "/api/v1/platform/users/me/projects", { session: root }),
      200,
    );
  const ids = (answer: { body: { projects: { id: string }[] } }) =>
    answer.body.projects.map((p) => p.id);
  expect(ids(await listed()), "nobody holds it before the claim").not.toContain(project.id);

  const init = expectStatus(
    await call(stack.router, "POST", `${projectPath(project.id)}/claim/init`, {
      bearer: project.secret,
      body: {},
    }),
    201,
  );
  // The claim link is the console's, on the public origin, through the router.
  const link = new URL(init.body.claim_url);
  expect(link.origin, init.describe).toBe(stack.router);
  expectStatus(await call(stack.router, "GET", `${link.pathname}${link.search}`), 200);

  const completed = expectStatus(
    await call(stack.router, "POST", `${projectPath(project.id)}/claim/complete`, {
      session: root,
      body: { challenge_id: init.body.challenge_id },
    }),
    200,
  );
  expect(completed.body.team_id, completed.describe).toBe(rootTeam);

  const after = await listed();
  const held = after.body.projects.find((p: { id: string }) => p.id === project.id);
  expect(held, `the platform lists it under the root's projects: ${after.describe}`).toBeTruthy();
  expect(held.team_id).toBe(rootTeam);
});

// The router cannot know a person's team default (it routes a create by its
// query and the client's region alone, deploy/cells/README.md rule 6), so a
// signed-in create that names no residency reaches eu1, which redirects it
// (307) to the same path with the team's default as `?residency=`; the router
// sends that to us1.
test.describe("a signed-in create without a residency ends in the team's default cell, us1", () => {
  test.beforeAll(async () => {
    const team = expectStatus(
      await call(stack.router, "GET", `/api/v1/platform/teams/${rootTeam}`, { session: root }),
      200,
    );
    expect(team.body.default_residency, `the bootstrap's default: ${team.describe}`).toBe("us1");
  });

  test("an API client is redirected to the cell", async () => {
    const body = { name: unique("e2e default") };
    const first = await call(stack.router, "POST", "/api/v1/projects", { bearer: pat, body });
    expect(first.status, first.describe).toBe(307);
    const location = first.headers.get("location") ?? "";
    expect(location, first.describe).toBe("/api/v1/projects?residency=us1");

    const followed = expectStatus(
      await call(stack.router, "POST", location, { bearer: pat, body }),
      201,
    );
    expect(followed.body.id, followed.describe).toMatch(/^proj_us1_/);
    expect(followed.body.claimed, followed.describe).toBe(true);
    expect(followed.body.team_id, followed.describe).toBe(rootTeam);
  });

  // The endpoint calls the API in its own process, on the platform, so a tool
  // follows no redirect and reaches no other cell.
  test("createProject over MCP creates nothing and says where the project belongs", async () => {
    const name = unique("e2e mcp default");
    const createProject = async (args: Record<string, unknown>) => {
      const answer = expectStatus(
        await call(stack.router, "POST", "/api/v1/mcp", {
          bearer: pat,
          headers: { accept: "application/json, text/event-stream" },
          body: {
            jsonrpc: "2.0",
            id: 1,
            method: "tools/call",
            params: { name: "createProject", arguments: { body: { name }, ...args } },
          },
        }),
        200,
      );
      return answer.body.result;
    };

    const answered = await createProject({});
    expect(answered).toMatchObject({
      isError: true,
      structuredContent: {
        status: 307,
        residency: "us1",
        location: "/api/v1/projects?residency=us1",
        message: expect.stringContaining("Nothing was created"),
      },
    });
    // What the answer says of a second call here holds.
    const named = await createProject({ residency: "us1" });
    expect(named).toMatchObject({ isError: true, structuredContent: { status: 421 } });

    const mine = expectStatus(
      await call(stack.router, "GET", "/api/v1/platform/users/me/projects", { session: root }),
      200,
    );
    const names = mine.body.projects.map((project: { name: string }) => project.name);
    expect(names, "neither call created it").not.toContain(name);
  });

  test("the CLI follows the redirect without --residency", async () => {
    const envelope = await zitadel(
      [
        "project",
        "create",
        "--server",
        stack.router,
        "--name",
        unique("e2e cli default"),
        "--origin",
        APP_ORIGIN,
      ],
      { ZITADEL_TOKEN: pat },
    );
    expect(envelope.status, envelope.transcript).toBe("ok");
    expect(envelope.data.project_id, envelope.transcript).toMatch(/^proj_us1_/);
    expect(envelope.data.region, envelope.transcript).toBe("us1");
    expect(envelope.data.team_id, envelope.transcript).toBe(rootTeam);
  });

  test("the CLI creates in the residency the console's command names", async () => {
    const envelope = await zitadel(
      [
        "project",
        "create",
        "--server",
        stack.router,
        "--residency",
        "us1",
        "--name",
        unique("e2e cli"),
        "--origin",
        APP_ORIGIN,
      ],
      { ZITADEL_TOKEN: pat },
    );
    expect(envelope.status, envelope.transcript).toBe("ok");
    expect(envelope.data.project_id, envelope.transcript).toMatch(/^proj_us1_/);
    expect(envelope.data.region, envelope.transcript).toBe("us1");
    expect(envelope.data.team_id, envelope.transcript).toBe(rootTeam);
  });
});

test("the CLI creates a team's project in that team's default cell, us1, without --residency", async () => {
  const team = await createTeam("us1");
  // The root is a platform admin, whom creating a team does not make a member.
  const { id: rootUser } = expectStatus(
    await call(stack.router, "GET", "/api/v1/platform/users/me", { session: root }),
    200,
  ).body;
  await joinTeam(team.id, rootUser, "admin");
  // A token of its own: a cell may keep its answer about the root's PAT from
  // before the team existed (ANSWER_FOR_MS).
  const token = await mintToken(root, ["project.write", "team.read"]);

  const envelope = await zitadel(
    [
      "project",
      "create",
      "--server",
      stack.router,
      "--team",
      team.name,
      "--name",
      unique("e2e cli team"),
      "--origin",
      APP_ORIGIN,
    ],
    { ZITADEL_TOKEN: token },
  );
  expect(envelope.status, envelope.transcript).toBe("ok");
  expect(envelope.data.project_id, envelope.transcript).toMatch(/^proj_us1_/);
  expect(envelope.data.region, envelope.transcript).toBe("us1");
  expect(envelope.data.team_id, envelope.transcript).toBe(team.id);
});

test("an admin of a team, who does not run the platform, creates in the team's cell and lists only their own", async () => {
  const created: { id: string; token: string }[] = [];
  for (const residency of ["us1", "eu1"] as const) {
    const person = await createPerson();
    const team = await createTeam(residency);
    await joinTeam(team.id, person.id, "admin");
    const cells = await call(stack.router, "GET", "/api/v1/platform/cells", {
      session: person.session,
    });
    expect(cells.status, `not a platform admin: ${cells.describe}`).toBe(403);

    const token = await mintToken(person.session, ["project.read", "project.write", "team.read"]);
    const envelope = await zitadel(
      [
        "project",
        "create",
        "--server",
        stack.router,
        "--team",
        team.name,
        "--name",
        unique(`e2e ${residency} admin`),
        "--origin",
        APP_ORIGIN,
      ],
      { ZITADEL_TOKEN: token },
    );
    expect(envelope.status, envelope.transcript).toBe("ok");
    expect(envelope.data.project_id, envelope.transcript).toMatch(
      new RegExp(`^proj_${residency}_`),
    );
    expect(envelope.data.team_id, envelope.transcript).toBe(team.id);
    created.push({ id: envelope.data.project_id, token });
  }

  // The platform lists them, wherever the project is. The root, a platform
  // admin, would see both.
  for (const { id, token } of created) {
    const mine = expectStatus(
      await call(stack.router, "GET", "/api/v1/platform/users/me/projects", { bearer: token }),
      200,
    );
    expect(
      mine.body.projects.map((project: { id: string }) => project.id),
      mine.describe,
    ).toEqual([id]);
  }
});

test("us1 refuses a create for a team the person does not admin", async () => {
  // us1 has only the platform's answer to go by: the team and its roles are there.
  const team = await createTeam("us1");
  const viewer = await createPerson();
  await joinTeam(team.id, viewer.id, "viewer");
  const stranger = await createPerson();
  for (const [who, person, status, code] of [
    ["a viewer of the team", viewer, 403, "team.admin_required"],
    ["a person outside the team", stranger, 404, "team.team_not_found"],
  ] as const) {
    const token = await mintToken(person.session, ["project.write", "team.read"]);
    const refused = await call(stack.router, "POST", "/api/v1/projects?residency=us1", {
      bearer: token,
      body: { name: unique("e2e refused"), team_id: team.id },
    });
    expect(refused.status, `${who}: ${refused.describe}`).toBe(status);
    expect(refused.body.code, `${who}: ${refused.describe}`).toBe(code);
  }
});

test("one session and one personal access token work in both cells through the router", async () => {
  const eu = await createHeld("eu1");
  const us = await createHeld("us1");
  for (const project of [eu, us]) {
    for (const [what, credential] of [
      ["the PAT", { bearer: pat }],
      ["the session", { session: root }],
    ] as const) {
      const read = await call(stack.router, "GET", projectPath(project.id), credential);
      expect(read.status, `${what} reads ${project.id}: ${read.describe}`).toBe(200);
      expect(read.body.id).toBe(project.id);
    }
    // A write with the session: the cookie and its CSRF token, in either cell.
    const name = unique("e2e renamed");
    const renamed = await call(stack.router, "PATCH", projectPath(project.id), {
      session: root,
      body: { name },
    });
    expect(renamed.status, `the session renames ${project.id}: ${renamed.describe}`).toBe(200);
    expect(renamed.body.name).toBe(name);
  }
});

test("a revoked role is refused on us1 within the cache window", async () => {
  const { id: memberId, session: member } = await createPerson();

  const project = await createHeld("us1");
  const granted = expectStatus(
    await call(stack.router, "POST", `${projectPath(project.id)}/role_assignments`, {
      session: root,
      body: { role: "viewer", user: { user_id: memberId } },
    }),
    201,
  );
  // us1 asks the platform about the member's session, and keeps the answer.
  const used = await call(stack.router, "GET", projectPath(project.id), { session: member });
  expect(used.status, `the member reads the project: ${used.describe}`).toBe(200);

  const revokedAt = Date.now();
  expectStatus(
    await call(
      stack.router,
      "DELETE",
      `${projectPath(project.id)}/role_assignments/${granted.body.id}`,
      { session: root },
    ),
    204,
  );
  const refused = await poll(
    "us1 refuses the revoked role",
    () => call(stack.router, "GET", projectPath(project.id), { session: member }),
    (answer) => answer.status !== 200,
    { timeoutMs: 20_000, intervalMs: 200 },
  );
  // A refusal hides the project (404), as for anyone without a role.
  expect([403, 404], refused.value.describe).toContain(refused.value.status);
  const tookMs = Date.now() - revokedAt;
  test.info().annotations.push({ type: "refused after", description: `${tookMs} ms` });
  expect(tookMs, "refused within us1's 10 s answer cache, and a request").toBeLessThanOrEqual(
    ANSWER_FOR_MS + 1_000,
  );
});

test("with the platform stopped, us1 answers 503 platform.unavailable to what needs it, and its end users still sign in", async () => {
  test.setTimeout(240_000);
  const project = await createHeld("us1");
  const endUser = await deployLoginWithUser(project.id, project.secret);
  // us1 asks the platform about the PAT on this project, and keeps the answer.
  const fresh = expectStatus(
    await call(stack.router, "GET", projectPath(project.id), { bearer: pat }),
    200,
  );
  const answeredAt = Date.now();
  expect(fresh.body.id).toBe(project.id);

  await stopService("platform");
  try {
    const platformPath = await call(stack.router, "GET", "/api/v1/platform/residencies");
    expect(
      platformPath.status,
      `the router has no platform to send to: ${platformPath.describe}`,
    ).toBe(502);

    // A credential us1 has no answer about needs the platform at once.
    const unseen = await call(stack.router, "GET", projectPath(project.id), { session: root });
    expect(unseen.status, unseen.describe).toBe(503);
    expect(unseen.body.code, unseen.describe).toBe("platform.unavailable");
    expect(unseen.headers.get("retry-after"), unseen.describe).toMatch(/^\d+$/);

    // A known one: a read is served from the stale answer; once the answer is
    // older than the cache window, a write needs the platform.
    const stale = await call(stack.router, "GET", projectPath(project.id), { bearer: pat });
    expect(stale.status, `a read on the stale answer: ${stale.describe}`).toBe(200);
    const write = await poll(
      "a write with the PAT needs the platform once its answer is stale",
      () =>
        call(stack.router, "PATCH", projectPath(project.id), {
          bearer: pat,
          body: { name: unique("e2e while down") },
        }),
      (answer) => answer.status !== 200,
      { timeoutMs: ANSWER_FOR_MS + 5_000, intervalMs: 250 },
    );
    expect(write.value.status, write.value.describe).toBe(503);
    expect(write.value.body.code, write.value.describe).toBe("platform.unavailable");
    expect(write.value.headers.get("retry-after"), write.value.describe).toMatch(/^\d+$/);
    expect(
      Date.now() - answeredAt,
      "the write was refused only after the cache window",
    ).toBeGreaterThanOrEqual(ANSWER_FOR_MS - 1_000);

    // The project's end users sign in at its hosted login: us1 alone.
    const session = await signInEndUser(project.id, project.secret, endUser);
    const me = await call(stack.router, "GET", `${projectPath(project.id)}/sessions/me`, {
      session: { token: session },
    });
    expect(me.status, `the end user's session while the platform is down: ${me.describe}`).toBe(
      200,
    );
    expect(me.body.state, me.describe).toBe("active");
  } finally {
    await startService("platform");
  }

  // Back: us1 asks the platform again, and the write goes through.
  await poll(
    "the PAT writes again once the platform is back",
    () =>
      call(stack.router, "PATCH", projectPath(project.id), {
        bearer: pat,
        body: { name: unique("e2e back") },
      }),
    (answer) => answer.status === 200,
    { timeoutMs: 30_000, intervalMs: 500 },
  );
});

test("a server answers 421 naming the right one for the other side's paths", async () => {
  const eu = await createHeld("eu1");
  const us = await createHeld("us1");

  const usOnPlatform = await call(stack.platform, "GET", projectPath(us.id), { bearer: pat });
  expect(usOnPlatform.status, usOnPlatform.describe).toBe(421);
  expect(usOnPlatform.body.code, usOnPlatform.describe).toBe("cell.misdirected");
  expect(misdirectedTo(usOnPlatform), usOnPlatform.describe).toEqual({
    served_by: "cell",
    cell_id: "us1",
  });

  const euOnUs1 = await call(stack.us1, "GET", projectPath(eu.id), { bearer: pat });
  expect(euOnUs1.status, euOnUs1.describe).toBe(421);
  expect(misdirectedTo(euOnUs1), euOnUs1.describe).toEqual({ served_by: "cell", cell_id: "eu1" });

  const platformOnUs1 = await call(stack.us1, "GET", "/api/v1/platform/residencies");
  expect(platformOnUs1.status, platformOnUs1.describe).toBe(421);
  expect(misdirectedTo(platformOnUs1), platformOnUs1.describe).toEqual({ served_by: "platform" });

  // Each answers its own, directly.
  expectStatus(await call(stack.platform, "GET", projectPath(eu.id), { bearer: pat }), 200);
  expectStatus(await call(stack.us1, "GET", projectPath(us.id), { bearer: pat }), 200);
});

test("a project's sealed credential is refused on another project, in either cell", async () => {
  const sealedFor = await createAnonymous("us");
  const otherInUs1 = await createAnonymous("us");
  const inEu1 = await createAnonymous();

  const own = await call(stack.router, "GET", projectPath(sealedFor.id), {
    bearer: sealedFor.secret,
  });
  expect(own.status, `its own project: ${own.describe}`).toBe(200);

  for (const target of [inEu1, otherInUs1]) {
    for (const [what, secret] of [
      ["project secret", sealedFor.secret],
      ["preview secret", sealedFor.preview],
    ] as const) {
      const refused = await call(stack.router, "GET", `${projectPath(target.id)}/schemas`, {
        bearer: secret,
      });
      expect(refused.status, `the ${what} on ${target.id}: ${refused.describe}`).toBe(403);
      expect(refused.body.code, refused.describe).toBe("auth.project_mismatch");
    }
  }

  // Relabelled for the other project, the secret does not open: its key is
  // the project's own, and the header is sealed with it. A secret of us1's
  // carries the cell prefix zs_us1_ before the sealed token, which both
  // projects share.
  const prefix = /^zs_[a-z0-9]+_/.exec(sealedFor.secret)?.[0] ?? "";
  expect(prefix, "a secret of a cell's project names the cell").toBe("zs_us1_");
  const [header = "", ...rest] = sealedFor.secret.slice(prefix.length).split(".");
  const claimed = JSON.parse(Buffer.from(header, "base64url").toString("utf8"));
  claimed.zitadel_project = otherInUs1.id;
  const relabelled =
    prefix + [Buffer.from(JSON.stringify(claimed)).toString("base64url"), ...rest].join(".");
  const forged = await call(stack.router, "GET", projectPath(otherInUs1.id), {
    bearer: relabelled,
  });
  expect(forged.status, `the relabelled secret: ${forged.describe}`).toBe(401);
});
