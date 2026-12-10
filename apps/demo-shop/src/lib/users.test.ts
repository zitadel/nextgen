import { describe, expect, it } from "vitest";

import { checkPassword, findUserByEmail, getUser, SHOP_USERS } from "./users";

describe("Shop's users table", () => {
  it("signs a seed user in with the password README.md lists", async () => {
    expect((await checkPassword("ana@example.com", "ana-shop-2026"))?.id).toBe("u_8812");
    expect((await checkPassword(" Ben@Example.com ", "ben-shop-2026"))?.id).toBe("u_8813");
  });

  it("refuses a wrong password and an unknown email", async () => {
    expect(await checkPassword("ana@example.com", "ben-shop-2026")).toBeUndefined();
    expect(await checkPassword("nobody@example.com", "ana-shop-2026")).toBeUndefined();
  });

  it("keeps bcrypt hashes in the $2a$ form an import takes", () => {
    for (const user of SHOP_USERS) {
      expect(user.passwordHash).toMatch(/^\$2a\$10\$[./A-Za-z0-9]{53}$/);
    }
    expect(getUser("u_8814")?.email).toBe("cara@example.com");
    expect(findUserByEmail("CARA@example.com")?.id).toBe("u_8814");
  });
});
