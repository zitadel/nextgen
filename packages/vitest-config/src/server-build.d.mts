/** Records a Vite server a browser command created, so the teardown closes it. */
export function recordServerBuild<T extends { close(): Promise<void> }>(server: T): T;

/** Closes every recorded server. Idempotent. */
export function closeServerBuilds(): Promise<void>;

/** The Vitest `globalSetup` that closes the servers when the run ends. */
export default function serverBuildSetup(): () => Promise<void>;
