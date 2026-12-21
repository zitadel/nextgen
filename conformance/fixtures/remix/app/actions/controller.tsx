import { ZitadelLogin, ZitadelSession } from "@zitadel/sdk-remix/components";
import { css } from "remix/component";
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
      return context.render(
        <Page title="Home">
          <nav
            mix={css({
              display: "flex",
              gap: "12px",
              fontFamily: "system-ui, sans-serif",
              color: "#f4f4f6",
            })}
          >
            <a href="/login" mix={css({ color: "inherit" })}>
              Sign in
            </a>
            <a href="/register" mix={css({ color: "inherit" })}>
              Create account
            </a>
            <a href="/profile" mix={css({ color: "inherit" })}>
              Profile
            </a>
          </nav>
        </Page>,
      );
    },
    login(context) {
      return context.render(
        <Page title="Sign in">
          <ZitadelLogin purpose="login" postSignInUrl="/profile" />
        </Page>,
      );
    },
    register(context) {
      return context.render(
        <Page title="Create account">
          <ZitadelLogin purpose="register" postSignInUrl="/profile" />
        </Page>,
      );
    },
    profile(context) {
      return context.render(
        <Page title="Profile">
          <ZitadelSession postSignOutUrl="/login" />
        </Page>,
      );
    },
  },
});
