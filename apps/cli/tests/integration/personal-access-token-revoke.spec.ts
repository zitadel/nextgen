import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp } from "@tests/helpers/project";

const UNKNOWN = "tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E";

const platform = usePlatformMock();

describe("personal-access-token revoke", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isNotZitadel();

        const result = await app.run([
          "personal-access-token",
          "revoke",
          UNKNOWN,
          "--force",
          "--json",
        ]);

        expect(result).toFail();
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isUnavailable();

        const result = await app.run([
          "personal-access-token",
          "revoke",
          UNKNOWN,
          "--force",
          "--json",
        ]);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await anApp();
      await app.signedIn();
      platform.servesAHostilePersonalAccessToken();
      const args = ["personal-access-token", "revoke", "tkn_hostile", "--force"];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("revokes the token", async () => {
        const app = await anApp();
        await app.signedIn();
        const token = await app.aPersonalAccessToken();

        const result = await app.run([
          "personal-access-token",
          "revoke",
          token,
          "--force",
          "--json",
        ]);

        expect(result).toSucceed();
      });

      it("leaves the person without it", async () => {
        const app = await anApp();
        await app.signedIn();
        const token = await app.aPersonalAccessToken();

        await app.run(["personal-access-token", "revoke", token, "--force", "--json"]);

        expect(await app.personalAccessTokenIds()).toEqual([]);
      });

      it("refuses a token the person does not hold", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([
          "personal-access-token",
          "revoke",
          UNKNOWN,
          "--force",
          "--json",
        ]);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("refuses an id that is no token's", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([
          "personal-access-token",
          "revoke",
          "inv_123",
          "--force",
          "--json",
        ]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it("refuses a bare revoke when no one can be asked", async () => {
        const app = await anApp();
        await app.signedIn();
        await app.aPersonalAccessToken();

        const result = await app.run(["personal-access-token", "revoke", "--force", "--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });
    });

    describe("without --force when no one can be asked", () => {
      it("is refused for confirmation", async () => {
        const app = await anApp();
        await app.signedIn();
        const token = await app.aPersonalAccessToken();

        const result = await app.run(["personal-access-token", "revoke", token, "--json"]);

        expect(result).toFailWith("E_CONFIRMATION_REQUIRED");
      });

      it("revokes nothing", async () => {
        const app = await anApp();
        await app.signedIn();
        const token = await app.aPersonalAccessToken();

        await app.run(["personal-access-token", "revoke", token, "--json"]);

        expect(await app.personalAccessTokenIds()).toEqual([token]);
      });
    });

    describe("a dry run", () => {
      it("revokes nothing", async () => {
        const app = await anApp();
        await app.signedIn();
        const token = await app.aPersonalAccessToken();

        await app.run(["personal-access-token", "revoke", token, "--dry-run", "--json"]);

        expect(await app.personalAccessTokenIds()).toEqual([token]);
      });
    });

    describe("rendered for a terminal", () => {
      it("names the token it revoked", async () => {
        const app = await anApp();
        await app.signedIn();
        const token = await app.aPersonalAccessToken();

        const result = await app.run(["personal-access-token", "revoke", token, "--force"]);

        expect(result).toPrint(token);
      });
    });
  });
});
