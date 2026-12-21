// zitadel-cli: managed-file v1
import { ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, ZITADEL_URL } from "astro:env/server";
import { createZitadelMiddleware } from "@zitadel/sdk-astro/server";

export const onRequest = createZitadelMiddleware({
  url: ZITADEL_URL,
  projectSecret: ZITADEL_PROJECT_SECRET,
  projectId: ZITADEL_PROJECT_ID,
  protectedRoutes: ["/profile"],
  loginPath: "/login",
});
