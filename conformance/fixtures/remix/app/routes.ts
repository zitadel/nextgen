import { get, route } from "remix/routes";

export const routes = route({
  assets: get("/assets/*path"),
  home: "/",
  login: "/login",
  register: "/register",
  profile: "/profile",
});
