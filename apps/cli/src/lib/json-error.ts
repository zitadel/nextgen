import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

/**
 * A JSON file whose root is not an object.
 */
export class JsonShapeError extends ZitadelLibError {
  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode = "E_VALIDATION";

  /**
   * Which failure this is, as the CLI keys its wording.
   */
  override readonly reason = "json-not-an-object";

  /**
   * The file that was read.
   */
  readonly path: string;

  /**
   * @param path - The file that was read.
   */
  constructor(path: string) {
    super(`${path} must contain a JSON object`);
    this.path = path;
    this.state({ path });
  }
}
