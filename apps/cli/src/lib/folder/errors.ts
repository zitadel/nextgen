import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

/**
 * Why a folder operation was refused, as the CLI words it.
 */
export type FolderReason = "folder-not-a-folder" | "folder-entry-unsupported";

/**
 * A path a folder operation cannot act on because of what is there.
 */
export class FolderError extends ZitadelLibError {
  /**
   * The error code it is reported with.
   */
  override readonly code: ZitadelErrorCode = "E_VALIDATION";

  /**
   * Why the operation was refused.
   */
  override readonly reason: FolderReason;

  /**
   * The path that is in the way.
   */
  readonly path: string;

  /**
   * @param reason - Why the operation was refused.
   * @param path - The path that is in the way.
   * @param message - What went wrong.
   */
  constructor(reason: FolderReason, path: string, message: string) {
    super(message);
    this.reason = reason;
    this.path = path;
    this.state({ path });
  }
}
