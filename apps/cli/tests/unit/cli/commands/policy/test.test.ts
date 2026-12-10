import { mkdir } from "node:fs/promises";
import { join } from "node:path";

import { Config } from "@oclif/core";
import type { SetupServer } from "msw/node";
import { describe, expect } from "vitest";

import PolicyTestCommand, {
  type PolicySuiteResult,
  type PolicyUnderTest,
} from "@/cli/commands/policy/test";
import { PolicyService, type ZitadelClient } from "@/lib/backend";
import {
  AUTHENTICATION_POLICY_NAME,
  CLIENT_ADMISSION_POLICY_NAME,
  Policy,
  PolicyTest,
  SignupPolicy,
} from "@/lib/zitadel";
import { PASSWORD_POLICY } from "@tests/helpers/config";
import { ZitadelError } from "@/lib/errors";
import { answering, refusal } from "@tests/helpers/api-answers";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { it } from "@tests/fixtures";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { PROJECT_ID } from "@tests/helpers/records";

/**
 * The CLI's oclif configuration, which a command is built with.
 */
const CONFIG = await Config.load({ root: cliPackageRoot });

/**
 * A password the policy refused for being too short.
 */
const TOO_SHORT = {
  allowed: false,
  code: "user.password_policy_violation",
  violations: { min_length: 12 },
};

/**
 * A case that held.
 */
const PASSED = {
  name: "long enough",
  passed: true,
  expected: { allowed: true },
  actual: { allowed: true },
};

/**
 * A case that did not hold.
 */
const FAILED = {
  name: "too short",
  passed: false,
  expected: { allowed: false, violations: ["min_length"] },
  actual: { allowed: true },
};

/**
 * `policy test` with its runner and its rendering reachable, to drive them
 * without a run.
 */
class ReachablePolicyTest extends PolicyTestCommand {
  /**
   * Evaluates every case of every test file against its policy.
   *
   * @param service - Where each case is evaluated.
   * @param tests - The test files.
   * @param policies - The policy each test file is evaluated against.
   * @returns Each test file's outcome, in file and case order.
   * @throws {@link ZitadelError} When the server cannot evaluate a case.
   */
  runCases(
    service: PolicyService,
    tests: readonly PolicyTest[],
    policies: ReadonlyMap<string, PolicyUnderTest>,
  ): Promise<readonly PolicySuiteResult[]> {
    return this.runPolicyTests(service, tests, policies);
  }

  /**
   * Renders the results for a terminal.
   *
   * @param results - Each test file's outcome.
   * @param release - The release the run was told to test against, if any.
   * @returns The rendering.
   */
  render(results: readonly PolicySuiteResult[], release?: string): string {
    return this.renderPolicyTestResults(results, release);
  }
}

/**
 * The command, built without a run.
 *
 * @returns The command, its runner and rendering reachable.
 */
function aCommand(): ReachablePolicyTest {
  return new ReachablePolicyTest([], CONFIG);
}

/**
 * A test file of the password policy whose every case is a password expected
 * to be allowed, named after it.
 *
 * @param path - The test file's path.
 * @param passwords - One case per password.
 * @returns The test file, as read.
 */
function aTestFile(path: string, passwords: readonly string[]): PolicyTest {
  return PolicyTest.of({
    path,
    body: {
      policy: PASSWORD_POLICY,
      cases: passwords.map((password) => {
        return { name: password, input: { password }, expect: { allowed: true } };
      }),
    },
  });
}

/**
 * A policy service whose server allows a password longer than two characters,
 * and answers only once every case has asked, the shortest password last.
 *
 * @param server - The test's MSW server.
 * @param cases - How many cases will ask.
 * @param client - The client it sends through.
 * @returns The service.
 */
function answeringBackwards(
  server: SetupServer,
  cases: number,
  client: ZitadelClient,
): PolicyService {
  const waiting: { readonly length: number; readonly answer: () => void }[] = [];
  answering(server, "evaluatePolicy", ({ body }) => {
    const length = "input" in body && "password" in body.input ? body.input.password.length : 0;
    return new Promise((resolve) => {
      waiting.push({
        length,
        answer: () => {
          resolve({ allowed: length > 2 });
        },
      });
      if (waiting.length === cases) {
        [...waiting]
          .sort((a, b) => {
            return b.length - a.length;
          })
          .forEach((ask) => {
            ask.answer();
          });
      }
    });
  });
  return new PolicyService(client, PROJECT_ID);
}

/**
 * A policy service whose server allows every case.
 *
 * @param server - The test's MSW server.
 * @param client - The client it sends through.
 * @returns The service.
 */
function allowingEverything(server: SetupServer, client: ZitadelClient): PolicyService {
  answering(server, "evaluatePolicy", { allowed: true });
  return new PolicyService(client, PROJECT_ID);
}

/**
 * Two test files of the password policy, five cases in all, of which the two
 * shortest passwords are no longer than two characters.
 */
const TWO_FILES = [
  aTestFile("one.test.json", ["a", "bb", "ccc"]),
  aTestFile("two.test.json", ["dddd", "eeeee"]),
];

/**
 * Where the password policy in these tests came from.
 */
const POLICY_FILE = { file: `.zitadel/policies/${PASSWORD_POLICY}.json` };

/**
 * The password policy, requiring twelve characters, by its name.
 */
const POLICIES = new Map([[PASSWORD_POLICY, { config: { min_length: 12 }, source: POLICY_FILE }]]);

describe("PolicyTestCommand.runPolicyTests", () => {
  describe("when the answers arrive out of order", () => {
    it("keeps the files in order", async ({ server, client }) => {
      const results = await aCommand().runCases(
        answeringBackwards(server, 5, client),
        TWO_FILES,
        new Map(),
      );

      expect(
        results.map((result) => {
          return result.file;
        }),
      ).toEqual(["one.test.json", "two.test.json"]);
    });

    it("keeps each file's cases in order", async ({ server, client }) => {
      const results = await aCommand().runCases(
        answeringBackwards(server, 5, client),
        TWO_FILES,
        new Map(),
      );

      expect(
        results.map((result) => {
          return result.cases.map((testCase) => {
            return testCase.name;
          });
        }),
      ).toEqual([
        ["a", "bb", "ccc"],
        ["dddd", "eeeee"],
      ]);
    });

    it("gives each case its own answer", async ({ server, client }) => {
      const results = await aCommand().runCases(
        answeringBackwards(server, 5, client),
        TWO_FILES,
        new Map(),
      );

      expect(
        results[0]?.cases.map((testCase) => {
          return testCase.passed;
        }),
      ).toEqual([false, false, true]);
    });
  });

  describe("with a policy of the name", () => {
    it("evaluates each case against the policy", async ({ server, client }) => {
      const evaluated = answering(server, "evaluatePolicy", { allowed: true });
      const service = new PolicyService(client, PROJECT_ID);

      await aCommand().runCases(service, [aTestFile("one.test.json", ["long enough"])], POLICIES);

      expect(evaluated.map(({ url, body }) => [url.searchParams.get("project_id"), body])).toEqual([
        [
          PROJECT_ID,
          {
            policy: PASSWORD_POLICY,
            config: { min_length: 12 },
            input: { password: "long enough" },
          },
        ],
      ]);
    });

    it("names where the policy came from", async ({ server, client }) => {
      const results = await aCommand().runCases(
        allowingEverything(server, client),
        [aTestFile("one.test.json", ["long enough"])],
        POLICIES,
      );

      expect(results[0]?.policy).toEqual(POLICY_FILE);
    });
  });

  describe("when the server refuses a case as invalid", () => {
    it("names the case and its policy", async ({ server, client }) => {
      answering(server, "evaluatePolicy", ({ body }) => {
        return "input" in body && "password" in body.input && body.input.password === "bb"
          ? refusal(400, "req.invalid", "the server's reason")
          : { allowed: true };
      });
      const service = new PolicyService(client, PROJECT_ID);

      const thrown = await rejectionOf(() => {
        return aCommand().runCases(service, TWO_FILES, POLICIES);
      });

      expect(thrown).toBeInstanceOf(ZitadelError);
      expect(thrown).toMatchObject({
        code: "E_VALIDATION",
        message: `The server refused the case "bb" of the ${PASSWORD_POLICY} policy: the server's reason`,
      });
    });
  });

  describe("with an authentication test file", () => {
    it("sends each case with its operation and facts, and no input", async ({ server, client }) => {
      const evaluated = answering(server, "evaluatePolicy", {
        allowed: false,
        violations: { mfa: true },
      });
      const service = new PolicyService(client, PROJECT_ID);
      const completed_factors = [{ method: "password", verified_at: "2026-04-28T15:32:00Z" }];
      const test = PolicyTest.of({
        path: PolicyTest.fileName(AUTHENTICATION_POLICY_NAME),
        body: {
          policy: AUTHENTICATION_POLICY_NAME,
          cases: [
            {
              name: "password only",
              operation: "auth.attempt.hand_off",
              facts: { completed_factors },
              expect: { allowed: false, violations: ["mfa"] },
            },
          ],
        },
      });
      const policies = new Map<string, PolicyUnderTest>([
        [
          AUTHENTICATION_POLICY_NAME,
          {
            config: { mfa_enabled: true },
            source: { file: ".zitadel/policies/authentication.json" },
          },
        ],
      ]);

      const results = await aCommand().runCases(service, [test], policies);

      expect(evaluated.map(({ body }) => body)).toEqual([
        {
          policy: AUTHENTICATION_POLICY_NAME,
          config: { mfa_enabled: true },
          operation: "auth.attempt.hand_off",
          facts: { completed_factors },
        },
      ]);
      expect(results[0]?.cases[0]?.passed).toBe(true);
    });
  });

  describe("with a sign-up test file", () => {
    it("sends each case in the operation's own shape, with its policy and no facts", async ({
      server,
      client,
    }) => {
      const evaluated = answering(server, "evaluatePolicy", { allowed: true });
      const service = new PolicyService(client, PROJECT_ID);
      const test = PolicyTest.of({
        path: PolicyTest.fileName(SignupPolicy.NAME),
        body: {
          policy: SignupPolicy.NAME,
          cases: [
            {
              name: "the built-in proof of work",
              input: { solved_challenge: "zitadel_pow" },
              expect: { allowed: true },
            },
          ],
        },
      });
      const policies = new Map<string, PolicyUnderTest>([
        [
          SignupPolicy.NAME,
          { config: { challenge: "zitadel_pow" }, source: { file: SignupPolicy.PATH } },
        ],
      ]);

      const results = await aCommand().runCases(service, [test], policies);

      expect(evaluated.map(({ url, body }) => [url.searchParams.get("project_id"), body])).toEqual([
        [
          PROJECT_ID,
          {
            policy: SignupPolicy.NAME,
            config: { challenge: "zitadel_pow" },
            input: { solved_challenge: "zitadel_pow" },
          },
        ],
      ]);
      expect(results[0]?.cases[0]?.passed).toBe(true);
    });
  });

  describe("with a client admission test file", () => {
    it("sends each case with the hosts its policy names", async ({ server, client }) => {
      const evaluated = answering(server, "evaluatePolicy", ({ body }) => {
        const admitted =
          "input" in body &&
          "client_id" in body.input &&
          body.input.client_id.includes("//client.");
        return admitted ? { allowed: true } : { allowed: false, code: "clientdoc.not_admitted" };
      });
      const service = new PolicyService(client, PROJECT_ID);
      const path = PolicyTest.fileName(CLIENT_ADMISSION_POLICY_NAME);
      const test = PolicyTest.of({
        path,
        body: {
          policy: CLIENT_ADMISSION_POLICY_NAME,
          cases: [
            {
              name: "a client the policy names",
              input: { client_id: "https://client.example.com/oauth/client-metadata.json" },
              expect: { allowed: true },
            },
            {
              name: "a client on another host",
              input: { client_id: "https://other.example.com/oauth/client-metadata.json" },
              expect: { allowed: false, code: "clientdoc.not_admitted" },
            },
          ],
        },
      });
      const policies = new Map<string, PolicyUnderTest>([
        [
          CLIENT_ADMISSION_POLICY_NAME,
          {
            config: { document_hosts: ["client.example.com"] },
            source: { file: Policy.fileName(CLIENT_ADMISSION_POLICY_NAME) },
          },
        ],
      ]);

      const results = await aCommand().runCases(service, [test], policies);

      expect(evaluated.map(({ body }) => body)).toEqual([
        {
          policy: CLIENT_ADMISSION_POLICY_NAME,
          config: { document_hosts: ["client.example.com"] },
          input: { client_id: "https://client.example.com/oauth/client-metadata.json" },
        },
        {
          policy: CLIENT_ADMISSION_POLICY_NAME,
          config: { document_hosts: ["client.example.com"] },
          input: { client_id: "https://other.example.com/oauth/client-metadata.json" },
        },
      ]);
      expect(results[0]?.cases.map((result) => result.passed)).toEqual([true, true]);
    });

    it("sends no list when there is no policy of the name", async ({ server, client }) => {
      const evaluated = answering(server, "evaluatePolicy", { allowed: true });
      const service = new PolicyService(client, PROJECT_ID);
      const test = PolicyTest.of({
        path: PolicyTest.fileName(CLIENT_ADMISSION_POLICY_NAME),
        body: {
          policy: CLIENT_ADMISSION_POLICY_NAME,
          cases: [
            {
              name: "any client",
              input: { client_id: "https://other.example.com/oauth/client-metadata.json" },
              expect: { allowed: true },
            },
          ],
        },
      });

      await aCommand().runCases(service, [test], new Map());

      // No list is not an empty list, which would admit nobody.
      expect(evaluated.map(({ body }) => body.config)).toEqual([{}]);
    });
  });
});

describe("PolicyTestCommand.renderPolicyTestResults", () => {
  it("names the policy file and each case, and the totals", () => {
    const suite = {
      name: PASSWORD_POLICY,
      file: `.zitadel/policies/${PASSWORD_POLICY}.test.json`,
      policy: POLICY_FILE,
      cases: [PASSED, FAILED],
    };

    const rendered = aCommand().render([suite]);

    expect(rendered).toBe(
      [
        `${PASSWORD_POLICY}  (.zitadel/policies/${PASSWORD_POLICY}.json)`,
        "  ✓ long enough",
        "  ✗ too short: expected refused (min_length), got allowed",
        "",
        "1 passed, 1 failed",
      ].join("\n"),
    );
  });

  describe("with no policy", () => {
    it.each([
      ["no release", undefined, "(no policy file, nothing enforced)"],
      ["a release", "rel_1", "(release rel_1 pins no policy, nothing enforced)"],
    ])("says nothing is enforced, against %s", (_against, release, said) => {
      const suite = { name: PASSWORD_POLICY, file: "", policy: null, cases: [PASSED] };

      const rendered = aCommand().render([suite], release);

      expect(rendered).toContain(said);
    });
  });

  describe("with a release's policy", () => {
    it("names the release and the revision it pins", () => {
      const suite = {
        name: PASSWORD_POLICY,
        file: "",
        policy: { revision_id: "polrev_1" },
        cases: [PASSED],
      };

      const rendered = aCommand().render([suite], "rel_1");

      expect(rendered).toContain("(release rel_1, revision polrev_1)");
    });
  });

  describe("when only the code differs", () => {
    it("shows both codes", () => {
      const suite = {
        name: PASSWORD_POLICY,
        file: "",
        policy: null,
        cases: [
          {
            name: "wrong code",
            passed: false,
            expected: { allowed: false, code: "user.password_empty", violations: ["min_length"] },
            actual: TOO_SHORT,
          },
        ],
      };

      const rendered = aCommand().render([suite]);

      expect(rendered).toContain(
        "  ✗ wrong code: expected refused (user.password_empty: min_length), got refused (user.password_policy_violation: min_length)",
      );
    });
  });
});

describe("PolicyTestCommand.execute", () => {
  describe("when a file of a kind that holds no policy cannot be read", () => {
    it("still looks for the policy tests", async ({ dir }) => {
      await mkdir(join(dir, ".zitadel/schemas/unreadable.json"), { recursive: true });

      const envelope = await PolicyTestCommand.run(["--cwd", dir, "--json"], CONFIG);

      expect(JSON.parse(JSON.stringify(envelope))).toEqual({
        cli_version: CONFIG.version,
        command: "policytestcommand",
        status: "skipped",
        reason: "no-policy-tests",
        source: "",
        data: { title: "No policy test files in .zitadel/policies" },
      });
    });
  });
});
