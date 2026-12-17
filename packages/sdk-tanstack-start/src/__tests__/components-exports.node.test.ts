import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as sdkReact from "@zitadel/sdk-react";
import ts from "typescript";
import { describe, expect, expectTypeOf, it } from "vitest";

import type {
  ZitadelFlowCompleteDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowStepDetail,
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
  ZitadelSignoutDetail,
} from "../components";
import * as tanstackReact from "../components";

/**
 * The names a package entry exports for types only: everything its published
 * declarations export, minus what its JavaScript exports at runtime.
 */
function typeOnlyExports(specifier: string, runtime: object): string[] {
  const options: ts.CompilerOptions = {
    module: ts.ModuleKind.ESNext,
    moduleResolution: ts.ModuleResolutionKind.Bundler,
    jsx: ts.JsxEmit.ReactJSX,
    skipLibCheck: true,
    noEmit: true,
  };
  const from = join(dirname(fileURLToPath(import.meta.url)), "..", "index.ts");
  const resolved = ts.resolveModuleName(specifier, from, options, ts.sys).resolvedModule;
  if (!resolved) {
    throw new Error(`cannot resolve ${specifier}`);
  }
  const program = ts.createProgram([resolved.resolvedFileName], options);
  const source = program.getSourceFile(resolved.resolvedFileName);
  const entry = source && program.getTypeChecker().getSymbolAtLocation(source);
  if (!entry) {
    throw new Error(`${specifier} has no module symbol`);
  }
  const values = new Set(Object.keys(runtime));
  return program
    .getTypeChecker()
    .getExportsOfModule(entry)
    .map((symbol) => symbol.name)
    .filter((name) => !values.has(name))
    .sort();
}

describe("@zitadel/sdk-tanstack-start/components exports", () => {
  it("exports only the standard types, all of them @zitadel/sdk-react's", () => {
    const names = typeOnlyExports("@zitadel/sdk-tanstack-start/components", tanstackReact);
    const sdkReactNames = typeOnlyExports("@zitadel/sdk-react", sdkReact);

    expect(names.filter((name) => !sdkReactNames.includes(name))).toEqual([]);
    expect(names).toEqual(
      [
        "ZitadelFlowBehavior",
        "ZitadelFlowPurpose",
        "ZitadelFlowStep",
        "ZitadelFlowCompleteDetail",
        "ZitadelFlowErrorDetail",
        "ZitadelFlowInputDetail",
        "ZitadelFlowRedirectDetail",
        "ZitadelFlowStepDetail",
        "ZitadelMyProfileProps",
        "ZitadelMyPasswordProps",
        "ZitadelMyAccountsProps",
        "ZitadelMyAppsProps",
        "ZitadelMyPasskeysProps",
        "ZitadelMyDeletionProps",
        "ZitadelMyDetailsProps",
        "ZitadelMySessionsProps",
        "ZitadelLoginProps",
        "ZitadelLogoutProps",
        "ZitadelSessionProps",
        "ZitadelSignInOptions",
        "ZitadelSignOutOptions",
        "ZitadelSignoutDetail",
        "ZitadelUserResult",
        "ZitadelUserSnapshot",
        "ZitadelUserStore",
        "ZitadelClientSession",
        "ZitadelSessionError",
        "ZitadelSessionErrorCode",
        "ZitadelSessionResult",
        "ZitadelSessionSnapshot",
        "ZitadelSessionStatus",
        "ZitadelSessionStore",
        "ZitadelSessionErrorDetail",
        "ZitadelProfileUpdateDetail",
      ].sort(),
    );
  }, 120_000);

  it("exports the widget event details and props as @zitadel/sdk-react's", () => {
    expectTypeOf<ZitadelFlowStepDetail>().toEqualTypeOf<sdkReact.ZitadelFlowStepDetail>();
    expectTypeOf<ZitadelFlowInputDetail>().toEqualTypeOf<sdkReact.ZitadelFlowInputDetail>();
    expectTypeOf<ZitadelFlowCompleteDetail>().toEqualTypeOf<sdkReact.ZitadelFlowCompleteDetail>();
    expectTypeOf<ZitadelFlowRedirectDetail>().toEqualTypeOf<sdkReact.ZitadelFlowRedirectDetail>();
    expectTypeOf<ZitadelFlowErrorDetail>().toEqualTypeOf<sdkReact.ZitadelFlowErrorDetail>();
    expectTypeOf<ZitadelSignoutDetail>().toEqualTypeOf<sdkReact.ZitadelSignoutDetail>();
    expectTypeOf<ZitadelLoginProps>().toEqualTypeOf<sdkReact.ZitadelLoginProps>();
    expectTypeOf<ZitadelLogoutProps>().toEqualTypeOf<sdkReact.ZitadelLogoutProps>();
    expectTypeOf<ZitadelSessionProps>().toEqualTypeOf<sdkReact.ZitadelSessionProps>();
    expectTypeOf<ZitadelMyPasswordProps>().toEqualTypeOf<sdkReact.ZitadelMyPasswordProps>();
    expectTypeOf<ZitadelMyAccountsProps>().toEqualTypeOf<sdkReact.ZitadelMyAccountsProps>();
    expectTypeOf<ZitadelMyAppsProps>().toEqualTypeOf<sdkReact.ZitadelMyAppsProps>();
    expectTypeOf<ZitadelMyPasskeysProps>().toEqualTypeOf<sdkReact.ZitadelMyPasskeysProps>();
    expectTypeOf<ZitadelMyDeletionProps>().toEqualTypeOf<sdkReact.ZitadelMyDeletionProps>();
    expectTypeOf<ZitadelMyProfileProps>().toEqualTypeOf<sdkReact.ZitadelMyProfileProps>();
    expectTypeOf<ZitadelMyDetailsProps>().toEqualTypeOf<sdkReact.ZitadelMyDetailsProps>();
    expectTypeOf<ZitadelMySessionsProps>().toEqualTypeOf<sdkReact.ZitadelMySessionsProps>();
  });
});
