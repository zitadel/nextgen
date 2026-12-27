// A web application with the hosted login of Zitadel.
import { createServer } from "node:http";

import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap } from "@zitadel/auth/guard";
import { toNodeHandler } from "@zitadel/auth/node";

const config = ZitadelAuthConfig.fromEnv(process.env);
const auth = new ZitadelAuth(config);
// The logout route, the proxy under /__nextgen and the OAuth metadata.
const routes = auth.routes();

// The login page loads the web component, which talks to Zitadel through the
// proxy of the library.
const loginPage = `<!doctype html>
<meta charset="utf-8">
<title>Sign in</title>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="${config.projectId}"></zitadel-login>
`;

const login = wrap(
  auth.guards.signedOut("/"),
  async () => new Response(loginPage, { headers: { "content-type": "text/html; charset=utf-8" } }),
);

const home = wrap(auth.guards.login(), async (_request, { session }) => {
  return new Response(`Hello ${session?.display ?? session?.identifier ?? session?.userId}\n`);
});

createServer(
  toNodeHandler((request) => {
    const { pathname } = new URL(request.url);
    if (pathname === "/login") {
      return login(request);
    }
    return pathname === "/" ? home(request) : routes(request);
  }),
).listen(3000, "localhost");
