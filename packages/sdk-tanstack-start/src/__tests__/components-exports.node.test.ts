import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as sdkReact from "@zitadel/sdk-react";
import ts from "typescript";
import { describe, expect, expectTypeOf, it } from "vitest";

import type {
  ZitadelLoginCompleteDetail,
  ZitadelLoginErrorDetail,
  ZitadelLoginInputDetail,
  ZitadelLoginRedirectDetail,
  ZitadelLoginStepDetail,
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
        "ZitadelLoginBehavior",
        "ZitadelSignInPurpose",
        "ZitadelLoginStep",
        "ZitadelLoginCompleteDetail",
        "ZitadelLoginErrorDetail",
        "ZitadelLoginInputDetail",
        "ZitadelLoginRedirectDetail",
        "ZitadelLoginStepDetail",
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
      ].sort(),
    );
  }, 120_000);

  it("exports the widget event details and props as @zitadel/sdk-react's", () => {
    expectTypeOf<ZitadelLoginStepDetail>().toEqualTypeOf<sdkReact.ZitadelLoginStepDetail>();
    expectTypeOf<ZitadelLoginInputDetail>().toEqualTypeOf<sdkReact.ZitadelLoginInputDetail>();
    expectTypeOf<ZitadelLoginCompleteDetail>().toEqualTypeOf<sdkReact.ZitadelLoginCompleteDetail>();
    expectTypeOf<ZitadelLoginRedirectDetail>().toEqualTypeOf<sdkReact.ZitadelLoginRedirectDetail>();
    expectTypeOf<ZitadelLoginErrorDetail>().toEqualTypeOf<sdkReact.ZitadelLoginErrorDetail>();
    expectTypeOf<ZitadelSignoutDetail>().toEqualTypeOf<sdkReact.ZitadelSignoutDetail>();
    expectTypeOf<ZitadelLoginProps>().toEqualTypeOf<sdkReact.ZitadelLoginProps>();
    expectTypeOf<ZitadelLogoutProps>().toEqualTypeOf<sdkReact.ZitadelLogoutProps>();
    expectTypeOf<ZitadelSessionProps>().toEqualTypeOf<sdkReact.ZitadelSessionProps>();
  });
});
