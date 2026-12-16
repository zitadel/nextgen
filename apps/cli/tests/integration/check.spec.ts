import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { usePlatformMock } from "@tests/helpers/platform";
import { aSetUpApp } from "@tests/helpers/project";
import { asTerminal } from "@tests/fixtures/terminal";

const platform = usePlatformMock();

describe("check", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("refuses a server that is not on this machine before it reaches it", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.checkLogin(["--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });
    });

    describe("that is down", () => {
      it("refuses a server that is not on this machine before it reaches it", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.checkLogin(["--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it("refuses when the server it starts for the run does not come up", async ({ daemon }) => {
        const app = await aSetUpApp();

        const result = await app.checkLoginOnItsOwnServer("dying", daemon.pidLog(), ["--json"]);

        expect(result).toFailWith("E_NETWORK");
        expect(result).toSuggestOnly(
          `start --cwd ${app.path}`,
          `check --server local --cwd ${app.path}`,
        );
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      const args = ["check"];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("refuses to run where the project lives, since that is not this machine", async () => {
        const app = await aSetUpApp();

        const result = await app.checkLogin(["--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it("suggests the run that starts a server of its own", async () => {
        const app = await aSetUpApp();

        const result = await app.checkLogin(["--json"]);

        expect(result).toSuggestOnly(`check --cwd ${app.path}`);
      });

      it("refuses to check the way back without a baseline to go back to", async () => {
        const app = await aSetUpApp();

        const result = await app.checkLogin(["--revert", "--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });
    });

    describe("rendered for a terminal", () => {
      it("shows the run that starts a server of its own", async () => {
        const app = await aSetUpApp();

        const result = await asTerminal(() => {
          return app.checkLogin();
        });

        expect(result).toSay(`check --cwd ${app.path}`);
      });
    });
  });
});
