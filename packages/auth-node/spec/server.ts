import { fileURLToPath } from "node:url";

import { GenericContainer, Wait } from "testcontainers";
import type { TestProject } from "vitest/node";

const image = "ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5";

declare module "vitest" {
  interface ProvidedContext {
    server: string;
  }
}

/**
 * One mock server for the whole run.
 */
export default async function setup(project: TestProject): Promise<() => Promise<void>> {
  const config = fileURLToPath(new URL("../../auth-testdata/navikt/config.json", import.meta.url));
  const container = await new GenericContainer(image)
    .withExposedPorts(8080)
    .withEnvironment({ JSON_CONFIG_PATH: "/config.json" })
    .withCopyFilesToContainer([{ source: config, target: "/config.json", mode: 0o444 }])
    .withWaitStrategy(Wait.forHttp("/zitadel/.well-known/openid-configuration", 8080))
    .start();
  project.provide("server", `http://${container.getHost()}:${container.getMappedPort(8080)}`);
  return async () => {
    await container.stop();
  };
}
