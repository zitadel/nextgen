import { type ZitadelAccessToken, ZitadelIdToken } from "../../src/credential/credential.ts";

it("keeps an access token and an ID token apart", () => {
  expectTypeOf(ZitadelIdToken.from("1")).not.toExtend<ZitadelAccessToken>();
  expectTypeOf<string>().not.toExtend<ZitadelAccessToken>();
});
