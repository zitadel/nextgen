import type { SetupServer } from "msw/node";
import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { rejectionOf } from "@tests/helpers/thrown-value";

import { ConflictError, ForbiddenError, InvalidError, NotFoundError } from "@/lib/backend/errors";
import { UserService } from "@/lib/backend/services/user";
import { answering, refusal } from "@tests/helpers/api-answers";

/** A user as the server lists and reads them. */
const ADA = { id: "user_1", identifier: "ada@example.com" } as const;

/** Answers what a user holds: a password, no passkey and one identity link. */
function answeringCredentials(server: SetupServer): void {
  answering(server, "getUserPasswordState", { set_at: "2026-01-01T00:00:00Z" });
  answering(server, "listUserPasskeys", { passkeys: [] });
  answering(server, "listUserIdentityLinks", { identity_links: [{ id: "lnk_1" }] });
}

describe("UserService.get", () => {
  it("finds a user by their identifier, ignoring case", async ({ server, client }) => {
    answering(server, "queryUsers", { users: [ADA] });

    await expect(new UserService(client, "proj_1").get("Ada@Example.com")).resolves.toEqual(ADA);
  });

  it.for([
    { identifier: "straße@example.com", reference: "STRASSE@example.com" },
    { identifier: "ẞ@example.com", reference: "ss@example.com" },
  ])(
    "folds $reference in full to find $identifier, as the server does",
    async (testCase, { server, client }) => {
      answering(server, "queryUsers", {
        users: [{ id: "user_1", identifier: testCase.identifier }],
      });

      await expect(new UserService(client, "proj_1").get(testCase.reference)).resolves.toEqual({
        id: "user_1",
        identifier: testCase.identifier,
      });
    },
  );

  it("asks for the first two users whose identifier starts with it", async ({ server, client }) => {
    const queried = answering(server, "queryUsers", { users: [ADA] });

    await new UserService(client, "proj_1").get("ada@example.com");

    expect(queried.map(({ body }) => body)).toEqual([
      {
        limit: 2,
        filter: [{ field: "identifier", operation: "starts_with", value: "ada@example.com" }],
      },
    ]);
  });

  it("finds an identifier spelled as a user id by the identifier when no user has that id", async ({
    server,
    client,
  }) => {
    answering(server, "getUser", refusal(404, "user.not_found"));
    answering(server, "queryUsers", { users: [{ id: "user_1", identifier: "user_alice" }] });

    await expect(new UserService(client, "proj_1").get("user_alice")).resolves.toEqual({
      id: "user_1",
      identifier: "user_alice",
    });
  });

  it("reads a reference spelled as a user id as one", async ({ server, client }) => {
    answering(server, "getUser", ADA);

    await expect(new UserService(client, "proj_1").get("user_1")).resolves.toEqual(ADA);
  });

  it("fails as the server failed when reading an id fails otherwise", async ({
    server,
    client,
  }) => {
    answering(server, "getUser", refusal(403, "user.permission_denied"));

    const error = await rejectionOf(() => {
      return new UserService(client, "proj_1").get("user_1");
    });

    expect(error).toBeInstanceOf(ForbiddenError);
  });

  describe("when the project holds no such user", () => {
    it.for([
      {
        reference: "ada@example.com",
        answers: [],
      },
      {
        reference: "user_9",
        answers: [["getUser", refusal(404, "user.not_found")]],
      },
    ] as const)("refuses $reference as not found", async (testCase, { server, client }) => {
      answering(server, "queryUsers", {
        users: [{ id: "user_1", identifier: `${testCase.reference}.au` }],
      });
      testCase.answers.forEach(([operation, answer]) => {
        answering(server, operation, answer);
      });

      const error = await rejectionOf(() => {
        return new UserService(client, "proj_1").get(testCase.reference);
      });

      expect(error).toBeInstanceOf(NotFoundError);
      expect(error).toMatchObject({
        message: `No user named "${testCase.reference}"`,
        hint: "Run `user list` to see the users this project has.",
      });
    });
  });

  describe("when users of more than one schema have the identifier", () => {
    it("refuses it as naming more than one user", async ({ server, client }) => {
      answering(server, "queryUsers", {
        users: [
          { id: "user_1", identifier: "ada@example.com" },
          { id: "user_2", identifier: "Ada@Example.com" },
        ],
      });

      const error = await rejectionOf(() => {
        return new UserService(client, "proj_1").get("ada@example.com");
      });

      expect(error).toBeInstanceOf(ConflictError);
      expect(error).toMatchObject({
        message: 'More than one user is named "ada@example.com"',
        hint: "Name the user by their id instead. Run `user list` to find it.",
        details: { reference: "ada@example.com", users: ["user_1", "user_2"] },
      });
    });

    it("finds the one user when the second only starts with it", async ({ server, client }) => {
      answering(server, "queryUsers", {
        users: [ADA, { id: "user_2", identifier: "ada@example.com.au" }],
      });

      await expect(new UserService(client, "proj_1").get("ada@example.com")).resolves.toEqual(ADA);
    });
  });

  describe("when the reference folds to as many characters as the server searches by", () => {
    it("refuses it rather than search by an identifier the server cuts short", async ({
      server,
      client,
    }) => {
      const reference = `${"ß".repeat(128)}a`;
      answering(server, "queryUsers", {
        users: [{ id: "user_1", identifier: reference }],
      });

      const error = await rejectionOf(() => {
        return new UserService(client, "proj_1").get(reference);
      });

      expect(error).toBeInstanceOf(InvalidError);
      expect(error).toMatchObject({
        message: `"${reference}" is too long to find a user by`,
        hint: "Name the user by their id instead. Run `user list` to find it.",
        details: { reference },
      });
    });

    it("still reads it as a user id", async ({ server, client }) => {
      const reference = `user_${"a".repeat(256)}`;
      answering(server, "getUser", { id: reference });

      await expect(new UserService(client, "proj_1").get(reference)).resolves.toEqual({
        id: reference,
      });
    });
  });
});

// A team admin may manage a team without reading its project's users. The
// server answers a user they may not read as none at all: 404 on the id and an
// empty page on a search.
describe("UserService.member", () => {
  it("takes an id the caller may not read as it is", async ({ server, client }) => {
    answering(server, "getUser", refusal(404, "user.not_found"));
    answering(server, "queryUsers", { users: [] });

    await expect(new UserService(client, "proj_1").member("user_9")).resolves.toEqual({
      id: "user_9",
      identifier: undefined,
    });
  });

  it("takes an id the server refuses to read as it is", async ({ server, client }) => {
    answering(server, "getUser", refusal(403, "user.permission_denied"));

    await expect(new UserService(client, "proj_1").member("user_9")).resolves.toEqual({
      id: "user_9",
      identifier: undefined,
    });
  });

  it("reads a user the caller may read", async ({ server, client }) => {
    answering(server, "getUser", ADA);

    await expect(new UserService(client, "proj_1").member("user_1")).resolves.toEqual(ADA);
  });

  it("refuses an identifier that names no user the caller may read, pointing at the id", async ({
    server,
    client,
  }) => {
    answering(server, "queryUsers", { users: [] });

    const error = await rejectionOf(() => {
      return new UserService(client, "proj_1").member("ada@example.com");
    });

    expect(error).toBeInstanceOf(NotFoundError);
    expect(error).toMatchObject({
      message: 'No user named "ada@example.com" that you may read',
    });
    expect((error as NotFoundError).hint).toContain("by their id");
  });

  it("refuses looking up by identifier when the search is refused", async ({ server, client }) => {
    answering(server, "queryUsers", refusal(403, "user.permission_denied"));

    const error = await rejectionOf(() => {
      return new UserService(client, "proj_1").member("ada@example.com");
    });

    expect(error).toBeInstanceOf(InvalidError);
  });
});

describe("UserService.exists", () => {
  it("is true for a project that has a user", async ({ server, client }) => {
    answering(server, "queryUsers", { users: [{ id: "usr_1" }] });

    await expect(new UserService(client, "proj_1").exists()).resolves.toBe(true);
  });

  it("is false for a project that has none", async ({ server, client }) => {
    answering(server, "queryUsers", { users: [] });

    await expect(new UserService(client, "proj_1").exists()).resolves.toBe(false);
  });

  it("asks for one user, since that settles it", async ({ server, client }) => {
    const queried = answering(server, "queryUsers", { users: [] });

    await new UserService(client, "proj_1").exists();

    expect(queried.map(({ body }) => body)).toEqual([{ limit: 1 }]);
  });
});

describe("UserService.hasIdentityLink", () => {
  it("is true for a user who signs in through a provider", async ({ server, client }) => {
    answering(server, "listUserIdentityLinks", { identity_links: [{ id: "lnk_1" }] });

    await expect(new UserService(client, "proj_1").hasIdentityLink("usr_1")).resolves.toBe(true);
  });

  it("is false for a user who holds none", async ({ server, client }) => {
    answering(server, "listUserIdentityLinks", { identity_links: [] });

    await expect(new UserService(client, "proj_1").hasIdentityLink("usr_1")).resolves.toBe(false);
  });

  it("answers a user who has gone since as holding none, rather than failing", async ({
    server,
    client,
  }) => {
    answering(server, "listUserIdentityLinks", refusal(404, "usr.not_found"));

    await expect(new UserService(client, "proj_1").hasIdentityLink("usr_1")).resolves.toBe(false);
  });

  it("raises anything else, so a refused read is not read as no links", async ({
    server,
    client,
  }) => {
    answering(server, "listUserIdentityLinks", refusal(403, "usr.permission_denied"));

    expect(
      await rejectionOf(() => new UserService(client, "proj_1").hasIdentityLink("usr_1")),
    ).toBeInstanceOf(ForbiddenError);
  });
});

describe("UserService.credentials", () => {
  it("returns the asked credentials the user holds", async ({ server, client }) => {
    answeringCredentials(server);

    await expect(
      new UserService(client, "proj_1").credentials("usr_1", ["password", "passkey", "sso"]),
    ).resolves.toEqual(new Set(["password", "sso"]));
  });

  it("reads only what is asked", async ({ server, client }) => {
    answeringCredentials(server);
    answering(server, "getUserPasswordState", refusal(403, "usr.permission_denied"));

    await expect(
      new UserService(client, "proj_1").credentials("usr_1", ["passkey"]),
    ).resolves.toEqual(new Set());
  });

  it("answers a user without a password as holding none", async ({ server, client }) => {
    answeringCredentials(server);
    answering(server, "getUserPasswordState", {});

    await expect(
      new UserService(client, "proj_1").credentials("usr_1", ["password"]),
    ).resolves.toEqual(new Set());
  });

  it("answers a user who has gone since as holding none", async ({ server, client }) => {
    answeringCredentials(server);
    answering(server, "listUserPasskeys", refusal(404, "usr.not_found"));

    await expect(
      new UserService(client, "proj_1").credentials("usr_1", ["passkey"]),
    ).resolves.toEqual(new Set());
  });

  it("discards what was read before the user went", async ({ server, client }) => {
    answeringCredentials(server);
    answering(server, "listUserPasskeys", { passkeys: [{ id: "pk_1" }] });
    answering(server, "getUserPasswordState", refusal(404, "usr.not_found"));

    await expect(
      new UserService(client, "proj_1").credentials("usr_1", ["passkey", "password"]),
    ).resolves.toEqual(new Set());
  });

  it("raises anything else, so a refused read is not read as no credential", async ({
    server,
    client,
  }) => {
    answeringCredentials(server);
    answering(server, "listUserPasskeys", refusal(403, "usr.permission_denied"));

    expect(
      await rejectionOf(() => new UserService(client, "proj_1").credentials("usr_1", ["passkey"])),
    ).toBeInstanceOf(ForbiddenError);
  });
});
