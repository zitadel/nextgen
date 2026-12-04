import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp } from "@tests/helpers/project";

const LOGIN = ["login", "--timeout", "1"];

const platform = usePlatformMock();

describe("login", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.isNotZitadel();

        const result = await app.run([...LOGIN, "--json"]);

        expect(result).toFail();
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.isUnavailable();

        const result = await app.run([...LOGIN, "--json"]);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await anApp();

      await app.inEveryRendering((how) =>
        app.run(how.json ? [...LOGIN, "--json"] : LOGIN, how.env),
      );
    });

    describe("--json", () => {
      it("stops waiting for a browser that never answers", async () => {
        const app = await anApp();

        const result = await app.run([...LOGIN, "--json"]);

        expect(result).toFailWith("E_AUTH");
      });
    });

    describe("piped, as an agent runs it", () => {
      it("says the link to sign in with, as the CLI's own client", async () => {
        const app = await anApp();

        const result = await app.run(LOGIN);

        expect(result).toPrint(
          "client_id=http%3A%2F%2Fmock.zitadel.test%2Foauth%2Fcli-client.json",
        );
      });
    });

    describe("a dry run", () => {
      it("signs nobody in", async () => {
        const app = await anApp();

        await app.run(["login", "--dry-run", "--json"]);

        expect(await app.run(["personal-access-token", "list", "--json"])).toFailWith(
          "E_CREDENTIAL_MISSING",
        );
      });
    });
  });
});
