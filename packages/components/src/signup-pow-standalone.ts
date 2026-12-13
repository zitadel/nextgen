/**
 * `solveSignupPow` alone, as the self-contained `dist/signup-pow-standalone.mjs`
 * for a page that renders its own sign-up form: the Go login SDK
 * (`packages/go/login`) embeds and serves this file.
 *
 * The gate exists to spend the effort of whoever is signing up, so it has to
 * run in their browser. A server that solved it would spend its own CPU on
 * every attempt, which is the opposite of what the gate is for.
 *
 * It is a function, not an element, so it arrives as a global for the page's
 * own script to call. Nothing else comes with it: no Lit, no orchestrator.
 */
import { solveSignupPow } from "./orchestrator/signup-pow.js";

declare global {
  // eslint-disable-next-line no-var
  var zitadelSolveSignupPow: typeof solveSignupPow;
}

globalThis.zitadelSolveSignupPow = solveSignupPow;
