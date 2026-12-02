import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp } from "@tests/helpers/project";

const platform = usePlatformMock();

describe("logout", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("still forgets the sign-in, which it never needed the server for", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isNotZitadel();

        const result = await app.run(["logout", "--json"]);

        expect(result).toSucceed();
      });
    });

    describe("that is down", () => {
      it("still forgets the sign-in", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isUnavailable();

        const result = await app.run(["logout", "--json"]);

        expect(result).toSucceed();
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await anApp();
      await app.signedIn();

      await app.inEveryRendering((how) =>
        app.run(how.json ? ["logout", "--json"] : ["logout"], how.env),
      );
    });

    describe("--json", () => {
      it("leaves the commands that act as the person without a sign-in", async () => {
        const app = await anApp();
        await app.signedIn();

        await app.run(["logout", "--json"]);

        expect(await app.run(["personal-access-token", "list", "--json"])).toFailWith(
          "E_CREDENTIAL_MISSING",
        );
      });

      it("says so when nobody was signed in", async () => {
        const app = await anApp();

        const result = await app.run(["logout", "--json"]);

        expect(result).toBeSkipped();
      });
    });

    describe("a dry run", () => {
      it("forgets nothing", async () => {
        const app = await anApp();
        await app.signedIn();

        await app.run(["logout", "--dry-run", "--json"]);

        expect(await app.personalAccessTokenIds()).toEqual([]);
      });
    });

    describe("rendered for a terminal", () => {
      it("says the person's tokens keep working", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run(["logout"]);

        expect(result).toSay("personal access tokens keep working");
      });
    });
  });
});
