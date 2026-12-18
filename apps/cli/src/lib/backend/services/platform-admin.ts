import type { ListPlatformAdmins200PlatformAdminsItem } from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";

/** A platform admin, as the list returns one. */
export type PlatformAdmin = Readonly<ListPlatformAdmins200PlatformAdminsItem>;

/**
 * The deployment's platform admins (ADR 098 §3): the users of the platform
 * project who hold `admin` on the platform. Only a platform admin reads them.
 *
 * @remarks
 * Making or ending a platform admin takes a fresh console sign-in, never a
 * token (ADR 098 §3), so this service only reads: the CLI holds a token.
 */
export class PlatformAdminService extends ApiService {
  /**
   * List the platform admins, the root account first.
   *
   * @returns Every platform admin.
   */
  async list(): Promise<readonly PlatformAdmin[]> {
    const listed = await this.client.listPlatformAdmins();
    return listed.platform_admins;
  }
}
