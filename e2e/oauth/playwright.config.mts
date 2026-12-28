import { join } from "node:path";

import { defineConfig } from "@playwright/test";
import { withZitadel } from "@zitadel/testing/playwright";
import {
  chromiumProjects,
  e2eActionTimeouts,
  e2eTimeouts,
  e2eTrace,
  inRepoZitadel,
  realLaneDefaults,
} from "../playwright.shared";
import { clientId, clientsPort, zitadelPort } from "./support/clients";

/**
 * OAuth clients we did not write for the test, against the built server with
 * the platform project bootstrapped and its authorization server on (the
 * lane's script sets NEXTGEN_OAUTH_ENABLED).
 *
 * No `app` entry: the instance serves the login and the console itself.
 */
const laneDir = import.meta.dirname;
const origin = `http://127.0.0.1:${zitadelPort}`;
const clientsDir = join(laneDir, ".zitadel-testing", "clients");

// The server fetches a client's metadata document over https, from the host
// below, whose certificate is made for the run. The instance inherits this.
process.env.SSL_CERT_FILE = join(clientsDir, "cert.pem");

const { webServer } = withZitadel({
  configDir: laneDir,
  port: zitadelPort,
  appOrigin: origin,
  zitadel: inRepoZitadel,
});

export default defineConfig({
  ...e2eTimeouts,
  testDir: "./src",
  ...realLaneDefaults("oauth"),
  use: {
    ...e2eActionTimeouts,
    baseURL: origin,
    // The clients' callback is on that host too.
    ignoreHTTPSErrors: true,
    trace: e2eTrace,
  },
  expect: { timeout: 10_000 },
  webServer: [
    {
      command: `node scripts/client-documents.mjs ${clientsPort} ${JSON.stringify(clientsDir)}`,
      url: clientId("ready"),
      ignoreHTTPSErrors: true,
      reuseExistingServer: false,
      cwd: laneDir,
      stdout: "pipe",
      stderr: "pipe",
    },
    ...webServer,
  ],
  projects: chromiumProjects,
});
