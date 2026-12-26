import { readFile } from "node:fs/promises";

import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelKeyFileSigner as ZitadelParsedKeyFileSigner } from "../jose/jose.ts";

/**
 * A signer from the key file of a ZITADEL service account or application. The
 * file is read once.
 *
 * @example
 * ```ts
 * const signer = await ZitadelKeyFileSigner.open("service-account.json");
 * ```
 */
export class ZitadelKeyFileSigner extends ZitadelParsedKeyFileSigner {
  /**
   * @throws ZitadelAuthError `config_invalid` for a file that cannot be read.
   */
  static async open(path: string | URL): Promise<ZitadelKeyFileSigner> {
    const content = await readFile(path, "utf8").catch((cause: unknown) => {
      throw new ZitadelAuthError("config_invalid", { field: "keyFile" }, { cause });
    });
    return new ZitadelKeyFileSigner(content);
  }
}
