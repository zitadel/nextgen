/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * It serves the mock Flow API, so a mounted widget talks to the same handlers the components
 * suite and Storybook use rather than a network that is not there, and initialises the zoneless
 * Angular testing environment, so a spec can render through `TestBed`. `TestBed` resets itself
 * between specs, so unlike the other SDKs this package needs no teardown of its own.
 */
import "@angular/compiler";
import { setupTestBed } from "@analogjs/vitest-angular/setup-testbed";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";

serveMockFlowApi();

setupTestBed();
