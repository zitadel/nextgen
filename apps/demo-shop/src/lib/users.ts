/**
 * Shop's own users, from before Zitadel arrived: a users table with bcrypt
 * password hashes and Shop's own ids. The on-ramp (docs/design/api/on-ramp.md)
 * brings them to Zitadel without a new password: Shop vouches for a user who
 * is signed in already, and an import carries the rest with these hashes.
 *
 * The table is fixed, in code, so every process of a serverless host has the
 * same one. The passwords are a demo's and public; README.md lists them.
 */
import bcrypt from "bcryptjs";

export interface ShopUser {
  /** Shop's own id: the subject of the user's `app:shop` link in Zitadel. */
  readonly id: string;
  readonly email: string;
  readonly name: string;
  /** bcrypt, `$2a$10$…`: a format Zitadel verifies on import (on-ramp.md §3). */
  readonly passwordHash: string;
}

export const SHOP_USERS: ReadonlyArray<ShopUser> = [
  {
    id: "u_8812",
    email: "ana@example.com",
    name: "Ana Lima",
    // ana-shop-2026
    passwordHash: "$2a$10$OBBj6lfPVzcKiOSPND57ReY5G.RpPT/k0ioIXmCOQ8ZKXk7yq2GBa",
  },
  {
    id: "u_8813",
    email: "ben@example.com",
    name: "Ben Okafor",
    // ben-shop-2026
    passwordHash: "$2a$10$QwNUM5JI8ydqtGbGtZn45OfQCSxtxOwDK6GhEn88DW7o3bD3p24Eq",
  },
  {
    id: "u_8814",
    email: "cara@example.com",
    name: "Cara Jensen",
    // cara-shop-2026
    passwordHash: "$2a$10$1lQK8MPS6I/Xo9p9Ok0H9eF3qMm6lhsEdokmzJDmCpMw56r8l39IW",
  },
];

/** A hash nobody's password matches, compared for unknown emails. */
const DECOY_HASH = "$2a$10$CwTycUXWue0Thq9StjUM0uJ8.Cq3XnWkvc5a2Yb4Q4R6sQ6sZ5bWe";

export const getUser = (id: string): ShopUser | undefined =>
  SHOP_USERS.find((user) => user.id === id);

export const findUserByEmail = (email: string): ShopUser | undefined => {
  const wanted = email.trim().toLowerCase();
  return SHOP_USERS.find((user) => user.email === wanted);
};

/** The user whose email and password match, or `undefined`; the same time either way. */
export async function checkPassword(
  email: string,
  password: string,
): Promise<ShopUser | undefined> {
  const user = findUserByEmail(email);
  // Compare against a hash even for an unknown email, so timing does not tell which emails exist.
  const ok = await bcrypt.compare(password, user?.passwordHash ?? DECOY_HASH);
  return ok && user !== undefined ? user : undefined;
}
