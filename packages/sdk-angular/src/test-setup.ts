/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * Specs get the mock Flow API from the `it` fixture of `@zitadel/api-mock/vitest-browser`, so a
 * mounted widget talks to the same handlers the components suite and Storybook use rather than a
 * network that is not there. It also initialises the zoneless Angular testing environment, so a
 * spec can render through `TestBed`. `TestBed` resets itself between specs; the hydration specs
 * write into `document.body`, so the components spec clears it in its own teardown.
 */
import "@angular/compiler";
import { setupTestBed } from "@analogjs/vitest-angular/setup-testbed";

setupTestBed();
