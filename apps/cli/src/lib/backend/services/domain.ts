import { DomNotProvenError } from "@zitadel/api/generated/errors";
import type {
  AddProjectDomain201,
  AddProjectDomain201DnsRecordsItem,
} from "@zitadel/api/generated/model";
import { z } from "zod";

import { ApiService } from "@/lib/backend/api-service";
import type { ZitadelClient } from "@/lib/backend/client";
import { ConflictError } from "@/lib/backend/errors";
import { VerifyProjectDomainResponse } from "@/lib/backend/schemas";

/** A custom domain, as the API answers it. */
export type CustomDomain = AddProjectDomain201;

/** A DNS record a custom domain needs. */
export type DnsRecord = AddProjectDomain201DnsRecordsItem;

/**
 * What a verification came to: `verified` with the domain, or `not-proven`
 * with the record that DNS does not hold yet.
 */
export type VerifyOutcome =
  | Readonly<{ outcome: "verified"; domain: CustomDomain }>
  | Readonly<{ outcome: "not-proven"; record: DnsRecord }>;

/**
 * The refusal of a domain that is not proven, which names the missing record:
 * the server wraps its own `details` in the response's.
 */
const NotProvenBody = z.object({
  details: z.object({ details: VerifyProjectDomainResponse.shape.dns_records.element }),
});

/**
 * The custom domains of one project: the hostnames its login is served on.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. Bound to one project at construction, so a call carries only what
 * is specific to it.
 */
export class DomainService extends ApiService {
  private readonly projectId: string;

  /**
   * Bind the service to a client and the project every call concerns.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project every call concerns.
   */
  constructor(client: ZitadelClient, projectId: string) {
    super(client);
    this.projectId = projectId;
  }

  /**
   * Add a hostname. Adding one the project already has answers it as stored.
   *
   * @param hostname - The hostname to add; without one, the name the server
   *   gives the project.
   * @returns The domain, with the DNS records to create.
   */
  async add(hostname?: string): Promise<CustomDomain> {
    return this.client.addProjectDomain(this.projectId, { hostname });
  }

  /**
   * Have the server look the domain's DNS record up.
   *
   * @param domainId - The domain to verify.
   * @returns `verified`, or `not-proven` when DNS does not hold the record.
   * @throws Any other failure as the client raised it, such as a hostname
   * another project verified before.
   */
  async verify(domainId: string): Promise<VerifyOutcome> {
    try {
      const domain = await this.client.verifyProjectDomain(this.projectId, domainId);
      return { outcome: "verified", domain };
    } catch (error) {
      if (error instanceof ConflictError && error.cause instanceof DomNotProvenError) {
        const missing = NotProvenBody.safeParse(error.cause.body);
        if (missing.success) {
          return { outcome: "not-proven", record: missing.data.details.details };
        }
      }
      throw error;
    }
  }
}
