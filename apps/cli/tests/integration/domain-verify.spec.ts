import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { aSetUpApp } from "@tests/helpers/project";

const HOSTNAME = "auth.acme.com";
const UNKNOWN = "dom_missing";

const platform = usePlatformMock();

describe("domain verify", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.run(["domain", "verify", UNKNOWN, "--json"]);

        expect(result).toFail();
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.run(["domain", "verify", UNKNOWN, "--json"]);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      const domain = await app.aDomain(HOSTNAME);
      platform.holdsTheRecordOf(domain);
      const args = ["domain", "verify", domain];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    it("holds its invariants for a hostile record that DNS does not hold", async () => {
      const app = await aSetUpApp();
      platform.servesAHostileDomain();
      const args = ["domain", "verify", "dom_hostile"];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("verifies a domain whose record DNS holds", async () => {
        const app = await aSetUpApp();
        const domain = await app.aDomain(HOSTNAME);
        platform.holdsTheRecordOf(domain);

        await app.run(["domain", "verify", domain, "--json"]);

        expect(await app.domainStatuses()).toEqual([`${HOSTNAME} verified`]);
      });

      it("refuses a domain whose record DNS does not hold", async () => {
        const app = await aSetUpApp();
        const domain = await app.aDomain(HOSTNAME);

        const result = await app.run(["domain", "verify", domain, "--json"]);

        expect(result).toFailWith("E_CONFLICT");
      });

      it("refuses a domain the project does not hold", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["domain", "verify", UNKNOWN, "--json"]);

        expect(result).toFailWith("E_NOT_FOUND");
      });
    });

    describe("a dry run", () => {
      it("verifies nothing", async () => {
        const app = await aSetUpApp();
        const domain = await app.aDomain(HOSTNAME);
        platform.holdsTheRecordOf(domain);

        await app.run(["domain", "verify", domain, "--dry-run", "--json"]);

        expect(await app.domainStatuses()).toEqual([`${HOSTNAME} pending`]);
      });
    });

    describe("rendered for a terminal", () => {
      it("names the hostname it verified", async () => {
        const app = await aSetUpApp();
        const domain = await app.aDomain(HOSTNAME);
        platform.holdsTheRecordOf(domain);

        const result = await app.run(["domain", "verify", domain]);

        expect(result).toPrint(HOSTNAME);
      });
    });
  });
});
