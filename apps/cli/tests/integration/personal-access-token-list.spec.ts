import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp } from "@tests/helpers/project";

const LIST = ["personal-access-token", "list"];

const platform = usePlatformMock();

describe("personal-access-token list", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isNotZitadel();

        const result = await app.run([...LIST, "--json"]);

        expect(result).toFail();
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await anApp();
        await app.signedIn();
        platform.isUnavailable();

        const result = await app.run([...LIST, "--json"]);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await anApp();
      await app.signedIn();
      platform.servesAHostilePersonalAccessToken();

      await app.inEveryRendering((how) => app.run(how.json ? [...LIST, "--json"] : LIST, how.env));
    });

    describe("--json", () => {
      it("lists the person's tokens, newest first", async () => {
        const app = await anApp();
        await app.signedIn();
        const first = await app.aPersonalAccessToken();
        const second = await app.aPersonalAccessToken();

        const ids = await app.personalAccessTokenIds();

        expect(ids).toEqual([second, first]);
      });

      it("never answers a token", async () => {
        const app = await anApp();
        await app.signedIn();
        await app.aPersonalAccessToken();

        const result = await app.run([...LIST, "--json"]);

        expect(result).not.toSay("zpat_");
      });

      it("refuses a run nobody signed in for", async () => {
        const app = await anApp();

        const result = await app.run([...LIST, "--json"]);

        expect(result).toFailWith("E_CREDENTIAL_MISSING");
      });

      it("acts as the token in ZITADEL_TOKEN when nobody signed in", async () => {
        const app = await anApp();

        const result = await app.run([...LIST, "--json"], { ZITADEL_TOKEN: "zpat_from_ci" });

        expect(result).toSucceed();
      });
    });

    describe("rendered for a terminal", () => {
      it("says when the person has none", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run(LIST);

        expect(result).toSay("You have no personal access tokens");
      });
    });
  });
});
