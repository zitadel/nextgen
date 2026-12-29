/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * Specs get the mock sign-in API from the `it` fixture of `@zitadel/api-mock/vitest-browser`, so a
 * mounted widget talks to the same handlers the components suite and Storybook use rather than a
 * network that is not there. It also initialises the zoneless Angular testing environment, so a
 * spec can render through `TestBed`. `TestBed` resets itself between specs; the hydration specs
 * write into `document.body`, so the components spec clears it in its own teardown.
 */
import "@angular/compiler";
import { setupTestBed } from "@analogjs/vitest-angular/setup-testbed";
import { configure } from "@testing-library/angular";

setupTestBed();

/**
 * A widget loads its template engine and locale on its first render, which on a cold run has taken
 * seconds, so `waitFor` and `findBy…` allow 30 s, as `expect.poll` does in `vitest.config.ts`.
 */
configure({ dom: { asyncUtilTimeout: 30_000 } });
