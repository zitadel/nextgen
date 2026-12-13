import type { InputSignalWithTransform, Type } from "@angular/core";
import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelMyConfig,
  ZitadelMyHandlers,
  ZitadelLoginConfig,
  ZitadelLoginHandlers,
  ZitadelLogoutConfig,
  ZitadelLogoutHandlers,
  ZitadelSessionConfig,
  ZitadelSessionHandlers,
} from "@zitadel/sdk-core/types";

import { describe, expect, expectTypeOf } from "vitest";

import type {
  ZitadelMyProfileProps,
  ZitadelMyDetailsProps,
  ZitadelMyPasswordProps,
  ZitadelMyAccountsProps,
  ZitadelMyAppsProps,
  ZitadelMyPasskeysProps,
  ZitadelMyDeletionProps,
  ZitadelMySessionsProps,
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
} from "../../lib/types";

import { ZitadelLogin } from "../../lib/zitadel-login.component";
import { ZitadelLogout } from "../../lib/zitadel-logout.component";
import { ZitadelSession } from "../../lib/zitadel-session.component";
import { ZitadelMyProfile } from "../../lib/zitadel-my-profile.component";
import { ZitadelMyPassword } from "../../lib/zitadel-my-password.component";
import { ZitadelMyAccounts } from "../../lib/zitadel-my-accounts.component";
import { ZitadelMyApps } from "../../lib/zitadel-my-apps.component";
import { ZitadelMyPasskeys } from "../../lib/zitadel-my-passkeys.component";
import { ZitadelMyDeletion } from "../../lib/zitadel-my-deletion.component";
import { ZitadelMyDetails } from "../../lib/zitadel-my-details.component";
import { ZitadelMySessions } from "../../lib/zitadel-my-sessions.component";

/**
 * The write type of every signal input of a component instance, keyed by input name.
 */
type InputsOf<Instance> = {
  readonly [K in keyof Instance as Instance[K] extends InputSignalWithTransform<
    infer _Read,
    infer _Written
  >
    ? K
    : never]?: Instance[K] extends InputSignalWithTransform<infer _Read, infer Written>
    ? Written
    : never;
};

/**
 * One object type with the keys, modifiers and value types of an intersection.
 *
 * The Props types are the shared config intersected with the shared handlers, and an intersection
 * is not the identical type to the single mapped object that `InputsOf` builds, even when both
 * describe the same keys. Flattening one side makes the equality assertions below compare what
 * they are about: the names, the optionality and the types.
 */
type Flattened<Props> = { [K in keyof Props]: Props[K] };

/**
 * Every key of a props type, as an object that fails to compile when a key is missing or extra.
 */
type KeysOf<Props> = { readonly [K in keyof Required<Props>]: true };

/**
 * Reads the input names Angular registered for a component class.
 *
 * Angular has no public API that lists the inputs of a component, so this reads the private
 * `ɵcmp.inputs` field. The specs below assert the list is not empty, so a future Angular that
 * moves the field fails loudly instead of comparing two empty sets.
 *
 * @param component - The component class to read.
 * @returns The sorted input names.
 */
function inputNames(component: Type<unknown>): string[] {
  const definition = (component as unknown as { ɵcmp: { inputs: Record<string, unknown> } }).ɵcmp;
  return Object.keys(definition.inputs).sort();
}

const loginKeys: KeysOf<ZitadelLoginProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  suppressPasswordToggle: true,
  purpose: true,
  flowName: true,
  postSignInUrl: true,
  forcePostSignInUrl: true,
  loginHint: true,
  resumeFlowId: true,
  locales: true,
  lang: true,
  onFlowStep: true,
  onFlowInput: true,
  onFlowComplete: true,
  onFlowRedirect: true,
  onFlowError: true,
};

const logoutKeys: KeysOf<ZitadelLogoutProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  postSignOutUrl: true,
  theme: true,
  profileUrl: true,
  lang: true,
  locales: true,
  onSignout: true,
  onSessionError: true,
};

const sessionKeys: KeysOf<ZitadelSessionProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  postSignOutUrl: true,
  heading: true,
  logoutLabel: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  lang: true,
  locales: true,
  onSignout: true,
  onSessionError: true,
};

const myProfileKeys: KeysOf<ZitadelMyProfileProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};

const myDetailsKeys: KeysOf<ZitadelMyDetailsProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};

const mySessionsKeys: KeysOf<ZitadelMySessionsProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};

const myPasswordKeys: KeysOf<ZitadelMyPasswordProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};

const myAccountsKeys: KeysOf<ZitadelMyAccountsProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};
const myAppsKeys: KeysOf<ZitadelMyAppsProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};
const myPasskeysKeys: KeysOf<ZitadelMyPasskeysProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};
const myDeletionKeys: KeysOf<ZitadelMyDeletionProps> = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  onSignout: true,
  onSessionError: true,
  onProfileUpdate: true,
};

describe("the exported props types describe what the components accept", () => {
  it("ZitadelMyProfileProps is accepted by ZitadelMyProfile", () => {
    type Accepted = InputsOf<ZitadelMyProfile>;

    expectTypeOf<keyof ZitadelMyProfileProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyProfileProps>().toExtend<Accepted>();
  });

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = InputsOf<ZitadelMyDetails>;

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
  });

  it("ZitadelMySessionsProps is accepted by ZitadelMySessions", () => {
    type Accepted = InputsOf<ZitadelMySessions>;

    expectTypeOf<keyof ZitadelMySessionsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMySessionsProps>().toExtend<Accepted>();
  });

  it("ZitadelMyPasswordProps is accepted by ZitadelMyPassword", () => {
    type Accepted = InputsOf<ZitadelMyPassword>;

    expectTypeOf<keyof ZitadelMyPasswordProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasswordProps>().toExtend<Accepted>();
  });

  it("ZitadelMyAccountsProps is accepted by ZitadelMyAccounts", () => {
    type Accepted = InputsOf<ZitadelMyAccounts>;

    expectTypeOf<keyof ZitadelMyAccountsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAccountsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyAppsProps is accepted by ZitadelMyApps", () => {
    type Accepted = InputsOf<ZitadelMyApps>;

    expectTypeOf<keyof ZitadelMyAppsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAppsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyPasskeysProps is accepted by ZitadelMyPasskeys", () => {
    type Accepted = InputsOf<ZitadelMyPasskeys>;

    expectTypeOf<keyof ZitadelMyPasskeysProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasskeysProps>().toExtend<Accepted>();
  });
  it("ZitadelMyDeletionProps is accepted by ZitadelMyDeletion", () => {
    type Accepted = InputsOf<ZitadelMyDeletion>;

    expectTypeOf<keyof ZitadelMyDeletionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDeletionProps>().toExtend<Accepted>();
  });

  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = InputsOf<ZitadelLogin>;

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = InputsOf<ZitadelLogout>;

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = InputsOf<ZitadelSession>;

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("the Props types equal the component inputs", () => {
  it.each([
    ["ZitadelLogin", ZitadelLogin, loginKeys],
    ["ZitadelLogout", ZitadelLogout, logoutKeys],
    ["ZitadelSession", ZitadelSession, sessionKeys],
    ["ZitadelMyProfile", ZitadelMyProfile, myProfileKeys],
    ["ZitadelMyDetails", ZitadelMyDetails, myDetailsKeys],
    ["ZitadelMyPassword", ZitadelMyPassword, myPasswordKeys],
    ["ZitadelMyAccounts", ZitadelMyAccounts, myAccountsKeys],
    ["ZitadelMyApps", ZitadelMyApps, myAppsKeys],
    ["ZitadelMyPasskeys", ZitadelMyPasskeys, myPasskeysKeys],
    ["ZitadelMyDeletion", ZitadelMyDeletion, myDeletionKeys],
    ["ZitadelMySessions", ZitadelMySessions, mySessionsKeys],
  ])("%s declares exactly the keys of its Props type", (_name, component, keys) => {
    const names = inputNames(component);

    expect(names.length).toBeGreaterThan(0);
    expect(names).toEqual(Object.keys(keys).sort());
  });

  it("types the inputs of each component as its shared config and callbacks", () => {
    expectTypeOf<ZitadelLoginProps>().toEqualTypeOf<ZitadelLoginConfig & ZitadelLoginHandlers>();
    expectTypeOf<ZitadelLogoutProps>().toEqualTypeOf<ZitadelLogoutConfig & ZitadelLogoutHandlers>();
    expectTypeOf<ZitadelSessionProps>().toEqualTypeOf<
      ZitadelSessionConfig & ZitadelSessionHandlers
    >();
    expectTypeOf<InputsOf<ZitadelLogin>>().toEqualTypeOf<Flattened<ZitadelLoginProps>>();
    expectTypeOf<InputsOf<ZitadelLogout>>().toEqualTypeOf<Flattened<ZitadelLogoutProps>>();
    expectTypeOf<InputsOf<ZitadelSession>>().toEqualTypeOf<Flattened<ZitadelSessionProps>>();
    expectTypeOf<ZitadelMyProfileProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMyDetailsProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMySessionsProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMyPasswordProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMyAccountsProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMyAppsProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMyPasskeysProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<ZitadelMyDeletionProps>().toEqualTypeOf<ZitadelMyConfig & ZitadelMyHandlers>();
    expectTypeOf<InputsOf<ZitadelMyProfile>>().toEqualTypeOf<Flattened<ZitadelMyProfileProps>>();
    expectTypeOf<InputsOf<ZitadelMyDetails>>().toEqualTypeOf<Flattened<ZitadelMyDetailsProps>>();
    expectTypeOf<InputsOf<ZitadelMyPassword>>().toEqualTypeOf<Flattened<ZitadelMyPasswordProps>>();
    expectTypeOf<InputsOf<ZitadelMyAccounts>>().toEqualTypeOf<Flattened<ZitadelMyAccountsProps>>();
    expectTypeOf<InputsOf<ZitadelMyApps>>().toEqualTypeOf<Flattened<ZitadelMyAppsProps>>();
    expectTypeOf<InputsOf<ZitadelMyPasskeys>>().toEqualTypeOf<Flattened<ZitadelMyPasskeysProps>>();
    expectTypeOf<InputsOf<ZitadelMyDeletion>>().toEqualTypeOf<Flattened<ZitadelMyDeletionProps>>();
    expectTypeOf<InputsOf<ZitadelMySessions>>().toEqualTypeOf<Flattened<ZitadelMySessionsProps>>();
  });
});
