import { component$ } from "@qwik.dev/core";
import { ZitadelLogin, ZitadelLogout, ZitadelSession } from "../index";
import { loginConfig, logoutConfig, sessionConfig } from "./config-parity";

// The components spreading the parity configs live outside the spec because Qwik loads a
// component's QRL by importing its module, and re-importing a spec file would re-run its
// `describe` calls.
export const LoginConfigHarness = component$(() => <ZitadelLogin {...loginConfig} />);

export const SessionConfigHarness = component$(() => <ZitadelSession {...sessionConfig} />);

export const LogoutConfigHarness = component$(() => <ZitadelLogout {...logoutConfig} />);
