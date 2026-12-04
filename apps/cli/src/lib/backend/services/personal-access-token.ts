import type {
  CreateMyPersonalAccessToken201,
  CreateMyPersonalAccessTokenBody,
  ListMyPersonalAccessTokensParams,
  ListMyPersonalAccessTokens200PersonalAccessTokensItem,
} from "@zitadel/api/generated/model";
import { pagedFunctions } from "@/lib/backend/client";
import { ApiService, type Page, type PageOptions } from "@/lib/backend/api-service";
import { Paging } from "@zitadel/api/runtime/paging";

/** One of the person's PATs as a list reports it: never the token. */
export type PersonalAccessToken = Readonly<ListMyPersonalAccessTokens200PersonalAccessTokensItem>;

/** A PAT a create just made, with the token only a create returns. */
export type CreatedPersonalAccessToken = Readonly<CreateMyPersonalAccessToken201>;

/** What {@link PersonalAccessTokenService.create} makes. */
export type PersonalAccessTokenInput = Readonly<CreateMyPersonalAccessTokenBody>;

/**
 * The personal access tokens of the person whose credential the client holds
 * (ADR 095): create one, list theirs, revoke one. They belong to the person,
 * not to a project, so no call names one.
 */
export class PersonalAccessTokenService extends ApiService {
  /**
   * Create a PAT. Its token is in this answer and in no later one.
   *
   * @param input - Its name, its scopes and when it expires.
   * @returns The PAT's record and its token.
   */
  async create(input: PersonalAccessTokenInput): Promise<CreatedPersonalAccessToken> {
    return this.client.createMyPersonalAccessToken({
      name: input.name,
      scopes: [...input.scopes],
      expires_at: input.expires_at,
    });
  }

  /**
   * List the person's PATs, newest first, a page at a time.
   *
   * @param query - The page size and the cursor to continue from.
   * @param options - `all` to drain every page instead of reading one.
   * @returns The items read, and the cursor to the next page when one remains.
   */
  async page(
    query: ListMyPersonalAccessTokensParams = {},
    options: PageOptions = {},
  ): Promise<Page<PersonalAccessToken>> {
    const paging = new Paging(pagedFunctions.listMyPersonalAccessTokens);
    return paging.collect(this.client.listMyPersonalAccessTokens.pages(query), {
      all: options.all === true,
    });
  }

  /**
   * Revoke one of the person's PATs: it stops working on its next call.
   *
   * @param tokenId - The PAT's id, `tkn_…`.
   */
  async revoke(tokenId: string): Promise<void> {
    await this.client.revokeMyPersonalAccessToken(tokenId);
  }
}
