// The ES module face of bin/binary.cjs, which holds the code: one copy, which
// both an import and a require() reach.
import binary from "./binary.cjs";

export const {
  supportedPlatforms,
  platformPackageName,
  serverBinaryPath,
  resolveServerBinary,
  ensureExecutable,
} = binary;
