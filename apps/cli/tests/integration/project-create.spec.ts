import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp, aSetUpApp } from "@tests/helpers/project";

const platform = usePlatformMock();

/** The origin the app is served from in these specs. */
const ORIGIN = "http://localhost:3000";

const CREATE = ["project", "create", "--origin", ORIGIN, "--non-interactive", "--json"];

/** The first deploy, which publishes the configuration `project create` wrote. */
const DEPLOY = ["deploy", "--message", "Default configuration", "--non-interactive", "--json"];

describe("project create", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.isNotZitadel();

        const result = await app.run(CREATE);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("links nothing", async () => {
        const app = await anApp();
        platform.isNotZitadel();

        await app.run(CREATE);

        expect(await app.hasProjectFile("zitadel.json")).toBe(false);
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.isUnavailable();

        const result = await app.run(CREATE);

        expect(result).toFailWith("E_NETWORK");
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await anApp();
      const args = ["project", "create", "--origin", ORIGIN];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("creates a project that admits the app's origin", async () => {
        const app = await anApp();

        await app.run(CREATE);

        expect(await app.projectOrigins()).toEqual([
          expect.objectContaining({ pattern: ORIGIN, kind: "primary" }),
        ]);
      });

      it("leaves a configuration the next deploy publishes", async () => {
        const app = await anApp();
        await app.run(CREATE);

        const result = await app.run(DEPLOY);

        expect(result).toSucceed();
      });

      it("refuses a folder that already holds a project", async () => {
        const app = await aSetUpApp();

        const result = await app.run(CREATE);

        expect(result).toFailWith("E_CONFLICT");
      });

      it("refuses a residency to a person who is not signed in", async () => {
        const app = await anApp();

        const result = await app.run([...CREATE, "--residency", "us1"]);

        expect(result).toFailWith("E_CREDENTIAL_MISSING");
      });

      it("refuses a residency on a server without cells", async () => {
        const app = await anApp();
        await app.signedIn();

        const result = await app.run([...CREATE, "--residency", "us1"]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it("creates no project when it refuses a residency", async () => {
        const app = await anApp();
        await app.signedIn();

        await app.run([...CREATE, "--residency", "us1"]);

        expect(await app.hasProjectFile("zitadel.json")).toBe(false);
      });
    });
  });
});
