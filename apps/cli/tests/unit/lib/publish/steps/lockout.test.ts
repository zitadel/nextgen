import type {
  QueryUsers200UsersItemMetadataStatus,
  QueryUsersBody,
} from "@zitadel/api/generated/model";
import type { OperationName } from "@zitadel/api/client";
import type { SetupServer } from "msw/node";
import { beforeEach, describe, expect, vi } from "vitest";

import { it } from "@tests/fixtures";

import type { Credential } from "@/lib/backend";
import type { StepContext } from "@/lib/publish/pipeline";
import { lockoutStep } from "@/lib/publish/steps/lockout";
import { warnings } from "@/lib/ui";
import type { JsonObject, JsonValue } from "@/lib/zitadel";
import { answering, answeringPages, refusal, type Sent } from "@tests/helpers/api-answers";
import { aConfig, aUserSchema } from "@tests/helpers/config";
import { aDeployment } from "@tests/helpers/records";
import { aStepContext } from "@tests/helpers/step-context";

/**
 * The revision id the project lists for `human-user`.
 */
const HUMAN = "https://schemas.test/human-user.json";

/**
 * The revision id the project lists for `employee`.
 */
const EMPLOYEE = "https://schemas.test/employee.json";

/**
 * The warning a check that could not finish adds.
 */
const UNFINISHED =
  "Could not finish checking existing users for sign-in lockouts: a request to the server failed.";

/**
 * The warning a check that cannot compare with the live release gives.
 */
const UNREADABLE =
  "Skipped the check for existing users this release leaves unable to sign in: the live release's schemas could not be read.";

/**
 * What is said of the one passkey-only user among three when passkeys go.
 */
const ONE_PASSKEY_USER =
  '1 of 3 existing users of "human-user" can only sign in with passkey, which this release disables, so they cannot sign in after it. Keep passkey enabled until they have another way in.';

/**
 * A user of the project, as the fake platform holds one.
 */
type AUser = Readonly<{
  id: string;
  objectType: string;
  status: QueryUsers200UsersItemMetadataStatus;
}>;

/**
 * What the fake platform holds and how it answers.
 */
type Platform = Readonly<{
  /**
   * The project's users.
   */
  users?: readonly AUser[];
  /**
   * The credentials each user holds; a user not named holds none.
   */
  held?: Readonly<Record<string, readonly Credential[]>>;
  /**
   * The schema revisions the project lists; `human-user` and `employee`, each
   * with a password and a passkey, unless given.
   */
  listing?: readonly Readonly<{ id: string; schema: JsonObject }>[];
  /**
   * The schema revisions the live release pins; nothing is deployed when left out.
   */
  pinned?: readonly string[];
  /**
   * Users whose credentials cannot be read.
   */
  credentialsUnreadableFor?: readonly string[];
  /**
   * Queries the platform refuses, by their filter.
   */
  refuses?: (filter: NonNullable<QueryUsersBody["filter"]>) => boolean;
  /**
   * Where the number of users each page served is recorded.
   */
  served?: number[];
}>;

/**
 * The requests the fake platform received.
 */
type Received = Readonly<{
  /**
   * The user queries, one per page asked for.
   */
  queried: readonly Sent<"queryUsers">[];
  /**
   * The password reads.
   */
  passwords: readonly Sent[];
  /**
   * The passkey reads.
   */
  passkeys: readonly Sent[];
  /**
   * The identity-link reads.
   */
  links: readonly Sent[];
}>;

/**
 * An active user of `objectType`.
 *
 * @param id - The user's id.
 * @param objectType - The object type of the user's schema.
 * @returns The user.
 */
function aUser(id: string, objectType = "human-user"): AUser {
  return { id, objectType, status: "active" };
}

/**
 * `count` active users of `objectType`, numbered from `<prefix>-0`.
 *
 * @param prefix - What each id starts with.
 * @param objectType - The object type of their schema.
 * @param count - How many.
 * @returns The users.
 */
function someUsers(prefix: string, objectType: string, count: number): AUser[] {
  return Array.from({ length: count }, (_, index) => {
    return aUser(`${prefix}-${index}`, objectType);
  });
}

/**
 * That each of `users` holds only a passkey.
 *
 * @param users - The users.
 * @returns What each holds.
 */
function onlyPasskeys(users: readonly AUser[]): Readonly<Record<string, readonly Credential[]>> {
  return Object.fromEntries(
    users.map(({ id }): [string, readonly Credential[]] => {
      return [id, ["passkey"]];
    }),
  );
}

/**
 * A schema listing password and passkey with only the `enabled` ones on, since
 * the contract takes no schema that lists no method.
 *
 * @param objectType - The schema's object type.
 * @param enabled - The methods it enables.
 * @returns The schema document.
 */
function enabling(objectType: string, ...enabled: string[]): JsonObject {
  return aUserSchema({
    objectType,
    "x-auth-methods": Object.fromEntries(
      ["password", "passkey"].map((method) => {
        return [method, { enabled: enabled.includes(method) }];
      }),
    ),
  });
}

/**
 * A `human-user` revision the schema contract refuses, since its identifier is
 * blank, with the given `x-auth-methods`.
 *
 * @param authMethods - The raw `x-auth-methods` value.
 * @returns The schema document.
 */
function refusedWith(authMethods: JsonValue): JsonObject {
  return aUserSchema({ "x-identifier": "", "x-auth-methods": authMethods });
}

/**
 * The step's view of a project on the fake platform: answers every request
 * the step sends.
 *
 * @param server - The test's MSW server.
 * @param platform - What the platform holds.
 * @returns The requests it received.
 */
function aPlatform(server: SetupServer, platform: Platform = {}): Received {
  const {
    users = [],
    held = {},
    listing = [
      { id: HUMAN, schema: enabling("human-user", "password", "passkey") },
      { id: EMPLOYEE, schema: enabling("employee", "password", "passkey") },
    ],
    pinned = [],
    credentialsUnreadableFor = [],
  } = platform;
  const holding = (userId: string | readonly string[] | undefined, method: Credential) => {
    return held[String(userId)]?.includes(method) === true;
  };
  const unreadable = (userId: string | readonly string[] | undefined) => {
    return credentialsUnreadableFor.includes(String(userId))
      ? refusal(403, "user.permission_denied")
      : undefined;
  };
  const pointers = pinned.map((revision_id) => {
    return { kind: "schema" as const, handle: "human-user", revision_id };
  });
  answeringPages(server, "listDeployments", {
    deployments: pointers.length === 0 ? [] : [aDeployment({ release: { pointers } })],
  });
  answeringPages(server, "listSchemas", { schemas: listing });
  return {
    queried: answering(server, "queryUsers", ({ body }) => {
      return pageOf(platform, users, body);
    }),
    links: answering(server, "listUserIdentityLinks", ({ params }) => {
      return (
        unreadable(params.user_id) ?? {
          identity_links: holding(params.user_id, "sso") ? [{}] : [],
        }
      );
    }),
    passwords: answering(server, "getUserPasswordState", ({ params }) => {
      return (
        unreadable(params.user_id) ??
        (holding(params.user_id, "password") ? { set_at: "2026-01-01T00:00:00Z" } : {})
      );
    }),
    passkeys: answering(server, "listUserPasskeys", ({ params }) => {
      return (
        unreadable(params.user_id) ?? {
          passkeys: holding(params.user_id, "passkey") ? [{}] : [],
        }
      );
    }),
  };
}

/**
 * Has the platform refuse every request for `operation`.
 *
 * @param server - The test's MSW server.
 * @param operation - The operation it refuses.
 */
function refusing(server: SetupServer, operation: OperationName): void {
  answering(server, operation, refusal(403, "forbidden"));
}

/**
 * The credentials the step read, by method, as the users it read them of.
 *
 * @param received - What the platform received.
 * @returns The users each method was read for.
 */
function credentialsRead(received: Received) {
  const users = (sent: readonly Sent[]) => {
    return sent.map(({ params }) => {
      return params.user_id;
    });
  };
  return {
    password: users(received.passwords),
    passkey: users(received.passkeys),
    sso: users(received.links),
  };
}

/**
 * One page of the users a query matches, as the platform answers it.
 *
 * @param platform - What the platform holds and refuses.
 * @param users - The project's users.
 * @param query - The query.
 * @returns The page.
 */
function pageOf(platform: Platform, users: readonly AUser[], query: QueryUsersBody) {
  const filter = query.filter ?? [];
  if (platform.refuses?.(filter)) {
    return refusal(403, "user.permission_denied");
  }
  const asked = (field: string) => {
    return filter.find((f) => {
      return f.field === field;
    })?.value;
  };
  const matching = users.filter((user) => {
    return user.status === asked("status") && user.objectType === asked("schema_object_type");
  });
  const start = Number(query.page_token ?? 0);
  const page = matching.slice(start, start + (query.limit ?? matching.length));
  platform.served?.push(page.length);
  const end = start + page.length;
  return {
    users: page.map((user) => {
      return {
        id: user.id,
        schema: user.objectType === "employee" ? EMPLOYEE : HUMAN,
        attributes: {},
        metadata: { status: user.status },
      };
    }),
    next_page_token: end < matching.length ? String(end) : null,
  };
}

/**
 * A deploy of `schemas`, each in a file of its own.
 *
 * @param schemas - The schema documents.
 * @returns The step's context.
 */
function aDeployOf(...schemas: readonly JsonObject[]): StepContext {
  return aStepContext({
    config: aConfig({
      schemas: Object.fromEntries(
        schemas.map((schema, index) => {
          return [`${index + 1}.json`, schema];
        }),
      ),
    }),
  });
}

beforeEach(() => {
  warnings.take();
});

/**
 * Run the step and say everything it found: the lockouts it hands back, then
 * the notes it warned with.
 *
 * @param context - The step's context.
 * @returns The lockouts, then the warnings.
 */
async function everythingSaid(context: StepContext): Promise<readonly string[]> {
  const result = await lockoutStep.run(context);
  return [...(result?.lockouts ?? []), ...warnings.take()];
}

describe("lockoutStep", () => {
  const users = [aUser("u1"), aUser("u2"), aUser("u3")];
  const passkeysOff = enabling("human-user", "password");

  it("runs for deploy only", () => {
    expect(lockoutStep.runsFor).toEqual(["deploy"]);
  });

  describe("when it finds users it would lock out", () => {
    it("hands them back as lockouts", async ({ server }) => {
      aPlatform(server, { users, pinned: [HUMAN], held: { u1: ["passkey"] } });

      const result = await lockoutStep.run(aDeployOf(passkeysOff));

      expect(result?.lockouts).toEqual([ONE_PASSKEY_USER]);
    });

    it("does not only warn about them", async ({ server }) => {
      aPlatform(server, { users, pinned: [HUMAN], held: { u1: ["passkey"] } });

      await lockoutStep.run(aDeployOf(passkeysOff));

      expect(warnings.take()).toEqual([]);
    });
  });

  describe("when it cannot finish the check", () => {
    it("hands back no lockouts", async ({ server }) => {
      aPlatform(server, { pinned: [HUMAN] });
      refusing(server, "queryUsers");

      const result = await lockoutStep.run(aDeployOf(passkeysOff));

      expect(result).toBeUndefined();
    });

    it("warns that the check did not finish", async ({ server }) => {
      aPlatform(server, { pinned: [HUMAN] });
      refusing(server, "queryUsers");

      await lockoutStep.run(aDeployOf(passkeysOff));

      expect(warnings.take()).toEqual([UNFINISHED]);
    });

    it("says so when something unexpected stops it", async ({ server }) => {
      aPlatform(server, { pinned: [HUMAN] });
      const context = aDeployOf(passkeysOff);
      vi.spyOn(context.config.schemas, "all", "get").mockImplementation(() => {
        throw new Error("forbidden");
      });

      const said = await everythingSaid(context);

      expect(said).toEqual([
        "Could not finish checking existing users for sign-in lockouts: an unexpected error stopped the check.",
      ]);
    });
  });

  describe("with a method the release disables", () => {
    it("counts only the users who hold nothing else", async ({ server }) => {
      aPlatform(server, {
        users,
        pinned: [HUMAN],
        held: { u1: ["passkey"], u2: ["passkey", "password"] },
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([ONE_PASSKEY_USER]);
    });

    it("counts only active users", async ({ server }) => {
      const deactivated = { ...aUser("d1"), status: "deactivated" as const };
      aPlatform(server, {
        users: [...users, deactivated],
        pinned: [HUMAN],
        held: { u1: ["passkey"], d1: ["passkey"] },
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([ONE_PASSKEY_USER]);
    });

    it("reads only the credentials of the methods lost and kept", async ({ server }) => {
      const received = aPlatform(server, { users: [aUser("u1")], pinned: [HUMAN] });

      await lockoutStep.run(aDeployOf(passkeysOff));

      expect(credentialsRead(received)).toEqual({ password: ["u1"], passkey: ["u1"], sso: [] });
    });

    it("warns about no user who holds neither method", async ({ server }) => {
      aPlatform(server, { users: [aUser("u1")], pinned: [HUMAN] });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([]);
    });

    it("asks to keep both methods when two are disabled", async ({ server }) => {
      aPlatform(server, {
        users,
        pinned: [HUMAN],
        held: { u1: ["passkey"], u2: ["password"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user")));

      expect(said).toEqual([
        '2 of 3 existing users of "human-user" can only sign in with password or passkey, which this release disables, so they cannot sign in after it. Keep them enabled until they have another way in.',
      ]);
    });

    it("compares with the revision the live release pins, not the newest one", async ({
      server,
    }) => {
      aPlatform(server, {
        users,
        listing: [
          { id: "sch_newest", schema: passkeysOff },
          { id: "sch_live", schema: enabling("human-user", "password", "passkey") },
        ],
        pinned: ["sch_live"],
        held: { u1: ["passkey"] },
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([ONE_PASSKEY_USER]);
    });
  });

  describe("with a schema the release leaves out", () => {
    const employees = [aUser("e1", "employee"), aUser("e2", "employee")];

    it("counts its users who can sign in today", async ({ server }) => {
      aPlatform(server, {
        users: [...users, ...employees],
        pinned: [HUMAN, EMPLOYEE],
        held: { e1: ["password"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user", "password", "passkey")));

      expect(said).toEqual([
        '1 of 2 existing users of "employee" cannot sign in after this release, because it leaves that schema out. Users cannot move between schemas, so keep its file in .zitadel/schemas/.',
      ]);
    });

    it("says nothing when the live release leaves it out already", async ({ server }) => {
      aPlatform(server, {
        users: employees,
        pinned: [HUMAN],
        held: { e1: ["password"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user", "password", "passkey")));

      expect(said).toEqual([]);
    });

    it("does not take it for left out while a schema at an address may be it", async ({
      server,
    }) => {
      const atAnAddress = { kind: "schema-url", url: "https://example.com/employee.json" };
      aPlatform(server, {
        users: employees,
        pinned: [HUMAN, EMPLOYEE],
        held: { e1: ["password"] },
      });

      const said = await everythingSaid(
        aDeployOf(enabling("human-user", "password", "passkey"), atAnAddress),
      );

      expect(said).toEqual([
        'Skipped the check for existing users of "employee": .zitadel/schemas/2.json points at an address, and only the server learns which users its schema is for.',
      ]);
    });
  });

  describe("with a release that strands nobody", () => {
    it.for<[string, Platform, JsonObject]>([
      ["keeps every method", { pinned: [HUMAN] }, enabling("human-user", "password", "passkey")],
      [
        "only changes the identifier, since users keep their own revision's",
        { pinned: [HUMAN] },
        { ...enabling("human-user", "password", "passkey"), "x-identifier": "username" },
      ],
      ["is the first one", {}, passkeysOff],
    ])("reads no users when it %s", async ([_why, platform, schema], { server }) => {
      const received = aPlatform(server, { users, held: onlyPasskeys(users), ...platform });

      const said = await everythingSaid(aDeployOf(schema));

      expect({ said, queried: received.queried }).toEqual({ said: [], queried: [] });
    });
  });

  describe("with a live revision the schema contract refuses", () => {
    it("counts the users of its methods", async ({ server }) => {
      aPlatform(server, {
        users,
        listing: [
          {
            id: HUMAN,
            schema: refusedWith({ password: { enabled: true }, passkey: { enabled: true } }),
          },
        ],
        pinned: [HUMAN],
        held: { u1: ["passkey"] },
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([ONE_PASSKEY_USER]);
    });

    it("counts SSO when it lists a provider", async ({ server }) => {
      aPlatform(server, {
        users,
        listing: [
          { id: HUMAN, schema: refusedWith({ sso: { enabled: true, providers: ["google"] } }) },
        ],
        pinned: [HUMAN],
        held: { u1: ["sso"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user")));

      expect(said).toEqual([
        '1 of 3 existing users of "human-user" can only sign in with sso, which this release disables, so they cannot sign in after it. Keep sso enabled until they have another way in.',
      ]);
    });

    it.for<[string, JsonValue]>([
      ["lists no provider", { enabled: true, providers: [] }],
      ["has no providers field", { enabled: true }],
      ["has providers that are not a list", { enabled: true, providers: "google" }],
    ])("does not count SSO when it %s", async ([_name, sso], { server }) => {
      aPlatform(server, {
        users,
        listing: [{ id: HUMAN, schema: refusedWith({ sso }) }],
        pinned: [HUMAN],
        held: { u1: ["sso"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user")));

      expect(said).toEqual([]);
    });

    it.for<[string, JsonValue]>([
      ["is switched off", { enabled: false }],
      ["is enabled by something other than true", { enabled: "true" }],
      ["has no enabled field", {}],
    ])("does not count a method that %s", async ([_name, password], { server }) => {
      aPlatform(server, {
        users,
        listing: [{ id: HUMAN, schema: refusedWith({ password, passkey: { enabled: true } }) }],
        pinned: [HUMAN],
        held: { u1: ["password", "passkey"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user")));

      expect(said).toEqual([ONE_PASSKEY_USER]);
    });

    it("cannot compare when it has no string object type", async ({ server }) => {
      const schema = { ...refusedWith({ password: { enabled: true } }), objectType: 5 };
      aPlatform(server, {
        users,
        listing: [{ id: HUMAN, schema }],
        pinned: [HUMAN],
        held: { u1: ["password"] },
      });

      const said = await everythingSaid(aDeployOf(enabling("human-user")));

      expect(said).toEqual([UNREADABLE]);
    });
  });

  describe("when reading the users", () => {
    const both = [enabling("human-user", "password"), enabling("employee", "password")];

    it("reads no more than the scan limit in all, across schemas", async ({ server }) => {
      const served: number[] = [];
      aPlatform(server, {
        users: [...someUsers("h", "human-user", 700), ...someUsers("e", "employee", 700)],
        pinned: [HUMAN, EMPLOYEE],
        served,
      });

      await lockoutStep.run(aDeployOf(...both));

      expect(
        served.reduce((total, count) => {
          return total + count;
        }, 0),
      ).toBe(1000);
    });

    it("gives every schema its own share of the scan limit", async ({ server }) => {
      const employees = someUsers("e", "employee", 3);
      aPlatform(server, {
        users: [...someUsers("h", "human-user", 700), ...employees],
        pinned: [HUMAN, EMPLOYEE],
        held: onlyPasskeys(employees),
      });

      const said = await everythingSaid(aDeployOf(...both));

      expect(said).toEqual([
        expect.stringContaining('3 of 3 existing users of "employee" can only sign in with'),
        'Checked only some of the users of "human-user" for sign-in lockouts (the read limit was reached), so a clean result is not proof.',
      ]);
    });

    it("looks up the credentials of only the first ones", async ({ server }) => {
      const received = aPlatform(server, {
        users: someUsers("h", "human-user", 250),
        pinned: [HUMAN],
      });

      await lockoutStep.run(aDeployOf(passkeysOff));

      expect(credentialsRead(received).passkey).toHaveLength(200);
    });

    it("gives the count as a lower bound when not every user was looked up", async ({ server }) => {
      aPlatform(server, {
        users: someUsers("h", "human-user", 250),
        pinned: [HUMAN],
        held: { "h-0": ["passkey"] },
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([
        expect.stringContaining('at least 1 of 250 existing users of "human-user"'),
      ]);
    });

    it("stops asking when a page is empty but still offers another", async ({ server }) => {
      aPlatform(server, { pinned: [HUMAN] });
      answering(server, "queryUsers", { users: [], next_page_token: "again" });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([expect.stringContaining("Checked only some of the users of")]);
    });
  });

  describe("with what the diff learned", () => {
    it("reads no users when no schema changed", async ({ server }) => {
      const received = aPlatform(server, { users, pinned: [HUMAN], held: onlyPasskeys(users) });

      await lockoutStep.run({ ...aDeployOf(passkeysOff), learned: { schemasChanged: false } });

      expect(received.queried).toEqual([]);
    });

    it("checks the users when a schema changed", async ({ server }) => {
      aPlatform(server, { users, pinned: [HUMAN], held: { u1: ["passkey"] } });

      const said = await everythingSaid({
        ...aDeployOf(passkeysOff),
        learned: { schemasChanged: true },
      });

      expect(said).toEqual([ONE_PASSKEY_USER]);
    });
  });

  describe("when the platform cannot answer", () => {
    it("keeps one schema's lockout when another schema's read fails", async ({ server }) => {
      aPlatform(server, {
        users: [...users, aUser("e1", "employee")],
        pinned: [HUMAN, EMPLOYEE],
        held: { u1: ["passkey"], e1: ["passkey"] },
        refuses: (filter) => {
          return filter.some((f) => {
            return f.value === "employee";
          });
        },
      });

      const said = await everythingSaid(aDeployOf(passkeysOff, enabling("employee", "password")));

      expect(said).toEqual([ONE_PASSKEY_USER, UNFINISHED]);
    });

    it("says the check could not finish when a credential read fails", async ({ server }) => {
      aPlatform(server, {
        users,
        pinned: [HUMAN],
        credentialsUnreadableFor: ["u1", "u2", "u3"],
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([UNFINISHED]);
    });

    it("keeps the other users' counts when one user's read fails", async ({ server }) => {
      aPlatform(server, {
        users,
        pinned: [HUMAN],
        held: { u1: ["passkey"], u3: ["passkey"] },
        credentialsUnreadableFor: ["u3"],
      });

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect(said).toEqual([`at least ${ONE_PASSKEY_USER}`, UNFINISHED]);
    });

    it.for<[string, Platform, readonly OperationName[]]>([
      ["a live revision is not in the listing", { pinned: ["sch_unlisted"] }, []],
      ["the schemas cannot be read", { pinned: [HUMAN] }, ["listSchemas"]],
      ["the live release cannot be read", {}, ["listDeployments"]],
    ])("says the check was skipped when %s", async ([_why, platform, failing], { server }) => {
      const received = aPlatform(server, { users, ...platform });
      for (const operation of failing) {
        refusing(server, operation);
      }

      const said = await everythingSaid(aDeployOf(passkeysOff));

      expect({ said, queried: received.queried }).toEqual({ said: [UNREADABLE], queried: [] });
    });
  });
});
