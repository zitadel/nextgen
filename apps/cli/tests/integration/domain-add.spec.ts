import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { aSetUpApp } from "@tests/helpers/project";

const HOSTNAME = "auth.acme.com";

const platform = usePlatformMock();

describe("domain add", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.run(["domain", "add", HOSTNAME, "--json"]);

        expect(result).toFail();
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.run(["domain", "add", HOSTNAME, "--json"]);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      const args = ["domain", "add", HOSTNAME];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    it("holds its invariants for a hostile record", async () => {
      const app = await aSetUpApp();
      platform.servesAHostileDomain();
      const args = ["domain", "add", HOSTNAME];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("leaves the project with the domain pending", async () => {
        const app = await aSetUpApp();

        await app.run(["domain", "add", HOSTNAME, "--json"]);

        expect(await app.domainStatuses()).toEqual([`${HOSTNAME} pending`]);
      });

      it("adds a hostname once", async () => {
        const app = await aSetUpApp();
        await app.aDomain(HOSTNAME);

        await app.run(["domain", "add", HOSTNAME, "--json"]);

        expect(await app.domainStatuses()).toEqual([`${HOSTNAME} pending`]);
      });

      it("refuses what is no hostname", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["domain", "add", "https://auth.acme.com", "--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });
    });

    describe("a dry run", () => {
      it("adds nothing", async () => {
        const app = await aSetUpApp();

        await app.run(["domain", "add", HOSTNAME, "--dry-run", "--json"]);

        expect(await app.domainStatuses()).toEqual([]);
      });
    });

    describe("rendered for a terminal", () => {
      it("shows the record to create", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["domain", "add", HOSTNAME]);

        expect(result).toPrint(`_zitadel-challenge.${HOSTNAME}`);
      });
    });
  });
});
