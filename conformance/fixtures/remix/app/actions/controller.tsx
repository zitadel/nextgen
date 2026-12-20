import { createController } from "remix/router";

import { assets } from "../assets.ts";
import { routes } from "../routes.ts";
import { Page } from "./page.tsx";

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
            post-sign-out-url="/login"
          ></zitadel-session>
        </Page>,
      );
    },
  },
});
