import { basename } from "node:path";

import { AUTHENTICATION_POLICY_NAME } from "@/lib/zitadel/resources/policies/types";
import type { BrokenFile } from "@/lib/zitadel/resources/broken";
import { Change } from "@/lib/zitadel/change";
import { Collection } from "@/lib/zitadel/resources/collection";
import type { ZitadelConfig } from "@/lib/zitadel/config";
import type { ReadableFile } from "@/lib/zitadel/resources/document";
import { PasswordPolicy } from "@/lib/zitadel/resources/policies/password";
import { Policy } from "@/lib/zitadel/resources/policies/policy";
import { SignupPolicy } from "@/lib/zitadel/resources/policies/signup";
import { PolicyTest } from "@/lib/zitadel/resources/policies/suite";
import type { PolicySelection } from "@/lib/zitadel/resources/policies/types";
import { CONFIG_DIRECTORIES } from "@/lib/zitadel/types";

/**
 * The policies under `.zitadel/policies/`, and the test files
 * beside them.
 */
export class Policies extends Collection<Policy> {
  /**
   * The kinds of file the collection owns: policies and their test files.
   */
  readonly kinds = ["policy", "policy-test"] as const;

  /**
   * The policies' test files, which `zitadel policy test` runs and a
   * release never carries.
   */
  readonly tests: readonly PolicyTest[];

  /**
   * Hold the policies of a configuration and their test files.
   *
   * @param config - The configuration the collection is part of.
   * @param documents - The policies.
   * @param tests - The policies' test files.
   */
  constructor(config: ZitadelConfig, documents: readonly Policy[], tests: readonly PolicyTest[]) {
    super(config, documents);
    this.tests = tests;
  }

  /**
   * Read a policy file into the class that knows its policy name: a
   * {@link PasswordPolicy} for the password policy, a {@link SignupPolicy}
   * for the one that creates a user, a plain {@link Policy} for any other.
   *
   * @param file - The file.
   * @returns The policy, marked as read, or the broken file it is.
   */
  static read(file: ReadableFile): Policy | BrokenFile {
    if ("unparsed" in file) {
      return Policy.read(file);
    }
    if (file.body.policy === PasswordPolicy.NAME) {
      return PasswordPolicy.read(file);
    }
    if (file.body.policy === SignupPolicy.NAME) {
      return SignupPolicy.read(file);
    }
    return Policy.read(file);
  }

  /**
   * The password policy, which `project create` writes and keeps.
   *
   * @returns The password policy at its file, or
   *   `undefined` when there is none.
   */
  get password(): PasswordPolicy | undefined {
    const policy = this.get(PasswordPolicy.PATH);
    if (policy instanceof PasswordPolicy) {
      return policy;
    }
    return undefined;
  }

  /**
   * The sign-up policy, which `project create` writes and keeps.
   *
   * @returns The sign-up policy at its file, or
   *   `undefined` when there is none.
   */
  get signup(): SignupPolicy | undefined {
    const policy = this.get(SignupPolicy.PATH);
    if (policy instanceof SignupPolicy) {
      return policy;
    }
    return undefined;
  }

  /**
   * Whether the authentication policy requires more than one factor.
   *
   * @returns True when it sets `mfa_enabled`.
   */
  get requiresMfa(): boolean {
    return this.all.some((policy) => {
      return (
        policy.name === AUTHENTICATION_POLICY_NAME &&
        "mfa_enabled" in policy.config &&
        policy.config.mfa_enabled === true
      );
    });
  }

  /**
   * Remove the policy or the test file at a path, which saving the change
   * deletes.
   *
   * @remarks
   * The collection owns the test files, so one is removed as a policy is, and
   * a broken file of either kind, as {@link Collection.remove} says. A path
   * that holds none changes nothing.
   *
   * @param path - The file's project-relative path.
   * @returns The change.
   */
  override remove(path: string): Change {
    const test = this.tests.find((candidate) => {
      return candidate.path === path;
    });
    if (test === undefined) {
      return super.remove(path);
    }
    return new Change({ before: this.config, after: this.config.without(test) });
  }

  /**
   * Select the sound policies of some policy names, and say what is wrong with
   * the rest.
   *
   * @remarks
   * A policy with a problem is never "no policy": testing `{}` in its place
   * would report on a policy nobody wrote.
   *
   * @param names - The policy names whose policies are read; every one
   *   when empty.
   * @returns The sound policies, and a line per problem found.
   */
  selectPolicies(names: readonly string[] = []): PolicySelection<Policy> {
    return this.select(this.all, "policy", Policy.fileName, names);
  }

  /**
   * Select the sound test files of some policy names, and say what is wrong with
   * the rest.
   *
   * @remarks
   * A policy name asked for that has no test file is a problem too, so a typo
   * in the filter never passes silently.
   *
   * @param names - The policy names whose test files are read; every one
   *   when empty.
   * @returns The sound test files, and a line per problem found.
   */
  selectTests(names: readonly string[] = []): PolicySelection<PolicyTest> {
    const selection = this.select(this.tests, "policy-test", PolicyTest.fileName, names);
    const present = [
      ...this.tests,
      ...this.config.broken.filter((file) => {
        return file.kind === "policy-test";
      }),
    ];
    const missing = names
      .map(PolicyTest.fileName)
      .filter((name) => {
        return !present.some((test) => {
          return basename(test.path) === name;
        });
      })
      .map((name) => {
        return `${CONFIG_DIRECTORIES.policies}/${name} does not exist`;
      });
    return { documents: selection.documents, issues: [...selection.issues, ...missing] };
  }

  /**
   * Select the sound documents of some policy names, and say what is wrong with
   * the rest: the documents' own findings, and every broken file's.
   *
   * @remarks
   * The policy names narrow the files by name before any is judged, so a broken
   * file of another policy name never blocks the ones asked for. The files are
   * reported in path order by code unit, the order a store reads them in.
   *
   * @param documents - The policies or the test files.
   * @param kind - Which of the two they are, which the broken files are
   *   filed under.
   * @param fileName - The name a document of a policy name must have.
   * @param names - The policy names whose documents are read; every one
   *   when empty.
   * @returns The sound documents, and a line per problem found, naming its file.
   */
  private select<T extends Policy | PolicyTest>(
    documents: readonly T[],
    kind: T["kind"],
    fileName: (name: string) => string,
    names: readonly string[],
  ): PolicySelection<T> {
    const wanted = new Set(names.map(fileName));
    const isWanted = (path: string): boolean => {
      return wanted.size === 0 || wanted.has(basename(path));
    };
    // Each document is checked once, and judged and reported from that one check.
    const checked = documents
      .filter((document) => {
        return isWanted(document.path);
      })
      .map((document) => {
        return { path: document.path, document, issues: document.check({}) };
      });
    const broken = this.config.broken
      .filter((file) => {
        return file.kind === kind && isWanted(file.path);
      })
      .map((file) => {
        return { path: file.path, document: undefined, issues: file.issues };
      });
    // The spread makes a fresh list, so sorting it changes nothing anyone else holds.
    // Paths compare by code unit, the order a store lists files in, whatever the locale.
    const judged = [...checked, ...broken].sort((a, b) => {
      if (a.path < b.path) {
        return -1;
      }
      if (a.path > b.path) {
        return 1;
      }
      return 0;
    });
    return {
      documents: checked
        .filter((entry) => {
          return entry.issues.length === 0;
        })
        .map((entry) => {
          return entry.document;
        }),
      issues: judged.flatMap((entry) => {
        return entry.issues.map((issue) => {
          return `${entry.path}: ${issue.message}`;
        });
      }),
    };
  }
}
