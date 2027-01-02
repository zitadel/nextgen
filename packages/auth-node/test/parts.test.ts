import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelV4Dialect, ZitadelV5Dialect } from "../src/dialect/dialect.ts";
import { createParts } from "../src/parts.ts";
import { ZitadelFakeIssuer } from "../src/testkit/issuer.ts";

// Node has no decorator: the options replace the parts.
describe("PartsHaveDefaultsAndADecoratorSeesThem", () => {
  it("fills every part with a default", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const parts = createParts(issuer.config(), {});
    expect(parts.services.cache).toBeDefined();
    expect(parts.services.locker).toBeDefined();
    expect(parts.credential).toBeDefined();
    expect(parts.dialect).toBeDefined();
  });

  it("reads the Nextgen dialect unless an option names another", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    expect(createParts(issuer.config(), {}).dialect).toBeInstanceOf(ZitadelV5Dialect);
    const v4 = new ZitadelV4Dialect();
    expect(createParts(issuer.config(), { dialect: v4 }).dialect).toBe(v4);
  });

  it("uses the part that an option names", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const credential = { authenticate: async (request: never) => request };
    expect(new ZitadelAuth(issuer.config(), { credential }).credential).toBe(credential);
  });
});
