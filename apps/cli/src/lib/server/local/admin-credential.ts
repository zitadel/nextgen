import { randomBytes } from "node:crypto";
import { homedir } from "node:os";
import { join } from "node:path";

import { defaultHumanUserSchemaUrl } from "@zitadel/config";
import { bootstrapUserDocument } from "@zitadel/config/bootstrap-user";

import { errorMessage } from "@/lib/errors";
import { Folder } from "@/lib/folder";
import { LocalServerError } from "./local-server-error";
import { ancestors } from "@/lib/paths";
import { sameLocalServer } from "@/lib/host";
import { isObject } from "@/lib/json";
import {
  findUpward,
  LOCAL_RUNTIME_DIR,
  PLATFORM_PROJECT_ID,
  readRuntimeMetadata,
  type RuntimeMetadata,
} from "./runtime";
import { SecretFile } from "@/lib/project/secret-file";

/**
 * The local admin's two files under `.zitadel/local/` (gitignored):
 *
 * - `admin.json` — the credential the CLI keeps: email, generated password, ids.
 * - `admin-user.json` — the server's bootstrap user document, passed to the
 *   binary as `--user-file`. Carries a PBKDF2 hash, never the password.
 *
 * The password is never printed. It exists so the CLI can sign the developer in
 * (see `sign-in.ts`) without them registering on their own server.
 */
export const LOCAL_ADMIN_FILE = `${LOCAL_RUNTIME_DIR}/admin.json`;
export const LOCAL_ADMIN_USER_FILE = `${LOCAL_RUNTIME_DIR}/admin-user.json`;

/** The local admin's sign-in identifier; the default user schema identifies users by email. */
export const LOCAL_ADMIN_EMAIL = "admin@zitadel.localhost";

const ADMIN_USER_ID = "user_localadmin";
const ADMIN_TEAM_ID = "team_localadmin";

export type LocalAdmin = {
  email: string;
  password: string;
  user_id: string;
  team_id: string;
};

/** The directory holding the local admin: `cwd`, or the nearest parent `zitadel start` ran in. */
export function findLocalAdminDir(cwd: string): Promise<string | undefined> {
  return findUpward(cwd, LOCAL_ADMIN_FILE);
}

/**
 * The local admin of the server at `serverUrl`: the nearest one, from `cwd`
 * upward, whose `start` recorded that server beside it and whose recorded server
 * is running. An admin beside another server's metadata holds a password this
 * server never imported, so it is passed over; so is one whose server is not
 * running, as whatever answers at its address then is not the server that
 * imported the password.
 *
 * @param cwd - Where to start looking.
 * @param serverUrl - The server the password would be sent to.
 * @param running - Whether a record's own process or container is running, checked for identity.
 * @returns The admin, or `undefined` when none belongs to a running server at that address.
 * @throws {LocalServerError} `admin-unreadable` or `admin-malformed` when the admin found cannot be read.
 */
export async function findLocalAdminFor(
  cwd: string,
  serverUrl: string,
  running: (runtime: RuntimeMetadata) => Promise<boolean>,
): Promise<LocalAdmin | undefined> {
  for (const dir of ancestors(cwd, homedir())) {
    if ((await findLocalAdminDir(dir)) !== dir) continue;
    const runtime = await readRuntimeMetadata(Folder.of(dir)).catch(() => {
      return undefined;
    });
    if (runtime && sameLocalServer(runtime.server_url, serverUrl) && (await running(runtime))) {
      return readLocalAdmin(Folder.of(dir));
    }
  }
  return undefined;
}

/**
 * Reads the local admin credential.
 *
 * @param folder - The folder `start` ran in.
 * @returns The credential, or `undefined` when `start` never wrote one.
 * @throws {LocalServerError} `admin-unreadable` or `admin-malformed` when the file cannot be read.
 */
export async function readLocalAdmin(folder: Folder): Promise<LocalAdmin | undefined> {
  const raw = await folder
    .readIfExists(LOCAL_ADMIN_FILE, { sensitive: true })
    .catch((error: unknown) => {
      // Only a missing file means `start` never created the admin. A file that
      // exists but cannot be read is still the credential the server imported,
      // and minting a replacement would leave the two holding different passwords.
      throw new LocalServerError(
        "admin-unreadable",
        "E_VALIDATION",
        `${LOCAL_ADMIN_FILE} cannot be read`,
        { path: join(folder.rootDir, LOCAL_ADMIN_FILE), cause: errorMessage(error) },
      );
    });
  if (raw === undefined) {
    return undefined;
  }

  try {
    const parsed: unknown = JSON.parse(raw);
    if (isLocalAdmin(parsed)) {
      return parsed;
    }
  } catch (error) {
    throw malformedAdminFile(folder.rootDir, error);
  }
  throw malformedAdminFile(folder.rootDir);
}

function isLocalAdmin(value: unknown): value is LocalAdmin {
  return (
    isObject(value) &&
    typeof value.email === "string" &&
    typeof value.password === "string" &&
    typeof value.user_id === "string" &&
    typeof value.team_id === "string"
  );
}

/**
 * Recovery needs both halves. `zitadel reset` clears the server's data but keeps
 * `admin.json`, so the next start would read the same broken file; deleting the
 * file alone leaves the server holding a hash of the old password, so the admin
 * could never sign in. Removing the file and resetting the data lets the next
 * start mint a fresh credential and import it.
 */
function malformedAdminFile(cwd: string, cause?: unknown): LocalServerError {
  const details = { path: join(cwd, LOCAL_ADMIN_FILE), directory: cwd };
  if (cause) {
    return new LocalServerError(
      "admin-malformed",
      "E_VALIDATION",
      `${LOCAL_ADMIN_FILE} is malformed`,
      { ...details, cause: errorMessage(cause) },
    );
  } else {
    return new LocalServerError(
      "admin-malformed",
      "E_VALIDATION",
      `${LOCAL_ADMIN_FILE} is malformed`,
      details,
    );
  }
}

/**
 * Creates the local admin on first use and (re)writes the server's bootstrap
 * user document, returning the credential and the document path for
 * `--user-file`. The server imports the user once; later starts skip it because
 * the user already exists, so the stored password stays valid.
 *
 * `builtinSchemaBase` is the server's `schema.builtin_public_base`, when the
 * environment overrides it. The platform project's default user schema is
 * published under that base, and a document naming a schema the server does
 * not have is bootstrapped against an empty placeholder — the admin could
 * never sign in.
 */
export async function ensureLocalAdmin(
  folder: Folder,
  builtinSchemaBase?: string,
): Promise<{ admin: LocalAdmin; userFile: string }> {
  await folder.mkdir(LOCAL_RUNTIME_DIR, { private: true });

  const admin = (await readLocalAdmin(folder)) ?? (await createLocalAdmin(folder));

  // Readable beyond the owner, unlike admin.json: the docker runtime mounts
  // this document into a container running as the host user, and an unreadable
  // file fails the server's bootstrap import at startup. It carries a hash.
  // Written beside it and renamed into place: a concurrent start may be
  // launching a server that reads this document, and a rename is atomic where
  // an in-place rewrite is not.
  const userFile = join(folder.rootDir, LOCAL_ADMIN_USER_FILE);
  const schemaUrl = defaultHumanUserSchemaUrl(builtinSchemaBase || undefined);
  await folder.writeText(
    LOCAL_ADMIN_USER_FILE,
    `${JSON.stringify(bootstrapUserDocument({ ...admin, project_id: PLATFORM_PROJECT_ID, schema_url: schemaUrl }), null, 2)}\n`,
    { shared: true },
  );
  await SecretFile.enforceMode(userFile, 0o644, { sensitive: true });

  return { admin, userFile };
}

/**
 * Mints the credential, or adopts the one a concurrent `zitadel start` in this
 * directory minted first. The write is exclusive so the two cannot each mint a
 * password and leave the bootstrap document holding the loser's hash.
 */
async function createLocalAdmin(folder: Folder): Promise<LocalAdmin> {
  const candidate: LocalAdmin = {
    // A fixed, clearly-local identity rather than anything inferred from Git
    // config, which can carry a stale, work, or noreply address.
    email: LOCAL_ADMIN_EMAIL,
    password: randomBytes(24).toString("base64url"),
    user_id: ADMIN_USER_ID,
    team_id: ADMIN_TEAM_ID,
  };

  const won = await writePrivateIfAbsent(folder, `${JSON.stringify(candidate, null, 2)}\n`);
  if (won) {
    return candidate;
  } else {
    return (await readLocalAdmin(folder)) ?? candidate;
  }
}

/**
 * Writes the admin file owner-only, reporting `false` when another run got there first. The file
 * is created exclusively, so only one run can create it.
 *
 * @param folder - The folder the admin lives in.
 * @param content - What the admin file holds.
 * @returns Whether this run created the file.
 * @throws When the file cannot be written for a reason other than being there already.
 */
async function writePrivateIfAbsent(folder: Folder, content: string): Promise<boolean> {
  try {
    await folder.writeText(LOCAL_ADMIN_FILE, content, {
      exclusive: true,
      sensitive: true,
    });
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "EEXIST") {
      return false;
    }
    throw error;
  }
  await SecretFile.enforceMode(join(folder.rootDir, LOCAL_ADMIN_FILE), 0o600, { sensitive: true });
  return true;
}
