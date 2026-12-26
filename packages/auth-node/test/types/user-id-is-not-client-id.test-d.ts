import { type ZitadelClientId, ZitadelUserId } from "../../src/identifier/identifiers.ts";

it("keeps a user ID and a client ID apart", () => {
  expectTypeOf(ZitadelUserId.from("1")).not.toExtend<ZitadelClientId>();
  expectTypeOf<string>().not.toExtend<ZitadelUserId>();
});
