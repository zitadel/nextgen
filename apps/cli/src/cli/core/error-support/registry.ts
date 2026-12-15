import { BACKEND_WORDINGS } from "./backend";
import { ENVIRONMENT_WORDINGS } from "./environment";
import { GIT_WORDINGS } from "./git";
import { IDP_WORDINGS } from "./idp";
import { PROJECT_WORDINGS } from "./project";
import { PUBLISH_WORDINGS } from "./publish";
import { SERVER_URL_WORDINGS } from "./server-url";
import { SIGN_IN_WORDINGS } from "./sign-in";
import { SYNC_WORDINGS } from "./sync";
import { TTL_WORDINGS } from "./ttl";
import { UPGRADE_WORDINGS } from "./upgrade";
import { VARIABLE_WORDINGS } from "./variable";
import { WIZARD_WORDINGS } from "./wizard";
import type { Wordings } from "./wording";
import { ZITADEL_WORDINGS } from "./zitadel";

/** One package's wordings, by reason. */
type PackageWordings = Readonly<Record<string, Wordings<string>[string]>>;

/** Every package's table, one each. */
const TABLES: readonly PackageWordings[] = [
  BACKEND_WORDINGS,
  ENVIRONMENT_WORDINGS,
  GIT_WORDINGS,
  IDP_WORDINGS,
  PROJECT_WORDINGS,
  PUBLISH_WORDINGS,
  SERVER_URL_WORDINGS,
  SIGN_IN_WORDINGS,
  SYNC_WORDINGS,
  TTL_WORDINGS,
  UPGRADE_WORDINGS,
  VARIABLE_WORDINGS,
  WIZARD_WORDINGS,
  ZITADEL_WORDINGS,
];

const ENTRIES = TABLES.flatMap((table) => {
  return Object.entries(table);
});

const REASONS = ENTRIES.map(([reason]) => {
  return reason;
});

const WORDED_TWICE = REASONS.filter((reason, index) => {
  return REASONS.indexOf(reason) !== index;
});

if (WORDED_TWICE.length > 0) {
  throw new Error(`Two packages word the same reason: ${WORDED_TWICE.join(", ")}`);
}

/**
 * Every package's wordings, by reason. A reason belongs to one package, so a
 * reason two packages word fails when this module loads.
 */
export const WORDINGS: PackageWordings = Object.fromEntries(ENTRIES);
