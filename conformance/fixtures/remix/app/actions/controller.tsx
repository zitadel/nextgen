import { createController } from "remix/router";

import { assets } from "../assets.ts";
import { routes } from "../routes.ts";
import { Page } from "./page.tsx";

const projectId = process.env.ZITADEL_PROJECT_ID;

export default createController(routes, {
  actions: {
    async assets(context) {
      return (await assets.fetch(context.request)) ?? new Response("Not Found", { status: 404 });
    },
    home(context) {
      return context.render(<Page title="Home" />);
    },
    login(context) {
      return context.render(
        <Page title="Sign in">
          <zitadel-login
            project-id={projectId}
            proxy-path="/__nextgen"
            purpose="login"
            post-sign-in-url="/profile"
          ></zitadel-login>
        </Page>,
      );
    },
    register(context) {
      return context.render(
        <Page title="Register">
          <zitadel-login
            project-id={projectId}
            proxy-path="/__nextgen"
            purpose="register"
            post-sign-in-url="/profile"
          ></zitadel-login>
        </Page>,
      );
    },
    profile(context) {
      return context.render(
        <Page title="Profile">
          <zitadel-session
            project-id={projectId}
            proxy-path="/__nextgen"
            post-sign-out-url="/login"
          ></zitadel-session>
        </Page>,
      );
    },
  },
});
