import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp } from "@tests/helpers/project";

const CREATE = [
  "personal-access-token",
  "create",
  "--name",
  "Deploy from CI",
  "--scope",
  "project.read",
];

const platform = usePlatformMock();

describe("personal-access-token create", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isNotZitadel();

        const result = await app.run([...CREATE, "--json"]);

        expect(result).toFail();
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isUnavailable();

        const result = await app.run([...CREATE, "--json"]);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await anApp();
      await app.signedIn();
      platform.servesAHostilePersonalAccessToken();

      await app.inEveryRendering((how) =>
        app.run(how.json ? [...CREATE, "--json"] : CREATE, how.env),
      );
    });

    describe("--json", () => {
      it("creates a token the person's list then holds", async () => {
        const app = await anApp();
        await app.signedIn();

        await app.run([...CREATE, "--json"]);

        expect(await app.personalAccessTokenIds()).toHaveLength(1);
      });

      it("answers the token, once", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([...CREATE, "--json"]);

        expect(result).toSay("zpat_");
      });

      it("refuses a run nobody signed in for", async () => {
        const app = await anApp();

        const result = await app.run([...CREATE, "--json"]);

        expect(result).toFailWith("E_CREDENTIAL_MISSING");
      });

      it("refuses a scope the sign-in does not hold", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([
          "personal-access-token",
          "create",
          "--name",
          "CI",
          "--scope",
          "variable.write",
          "--json",
        ]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it("refuses a sign-in that was not granted the create scope", async () => {
        const app = await anApp();
        await app.signedIn(["project.read", "offline_access"]);

        const result = await app.run([...CREATE, "--json"]);

        expect(result).toFailWith("E_AUTH");
      });

      it("refuses a lifetime past 90 days", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([...CREATE, "--expires-in", "91", "--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it("refuses to ask for a name when nobody can answer", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([
          "personal-access-token",
          "create",
          "--scope",
          "project.read",
          "--json",
        ]);

        expect(result).toFail();
      });
    });

    describe("a dry run", () => {
      it("creates nothing", async () => {
        const app = await anApp();
        await app.signedIn();

        await app.run([...CREATE, "--dry-run", "--json"]);

        expect(await app.personalAccessTokenIds()).toEqual([]);
      });
    });

    describe("rendered for a terminal", () => {
      it("prints the token", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run(CREATE);

        expect(result).toPrint("zpat_");
      });
    });
  });
});
