import { component$, Slot, useStylesScoped$ } from "@qwik.dev/core";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

/**
 * A plain function component, which is what an icon library exports. Qwik cannot serialize it.
 */
const Icon = () => {
  return <i>icon</i>;
};

/**
 * A component of the app's own that puts its `<Slot />` inside a session component.
 */
const MembersArea = component$(() => {
  return (
    <ZitadelSignedIn>
      <Slot />
    </ZitadelSignedIn>
  );
});

/**
 * The kinds of children an app puts inside the session components.
 */
export const SessionChildrenHarness = component$((props: { beside?: string }) => {
  useStylesScoped$(".styled { color: rgb(255, 0, 0); }");
  return (
    <>
      {props.beside}
      <ZitadelSignedIn>
        <a href="/profile" data-testid="function-component">
          <Icon />
          Profile
        </a>
      </ZitadelSignedIn>
      <ZitadelSignedIn>
        <div data-testid="outer">
          <ZitadelSignedIn>
            <b data-testid="nested-same">inner</b>
          </ZitadelSignedIn>
          <ZitadelSignedOut>
            <b data-testid="nested-opposite">never</b>
          </ZitadelSignedOut>
        </div>
      </ZitadelSignedIn>
      <table>
        <tbody>
          <ZitadelSignedIn>
            <tr data-testid="table-row">
              <td>Admin</td>
            </tr>
          </ZitadelSignedIn>
        </tbody>
      </table>
      <MembersArea>
        <b data-testid="slot">members</b>
      </MembersArea>
      <ZitadelSignedIn>
        <b class="styled" data-testid="scoped-style">
          painted
        </b>
      </ZitadelSignedIn>
      <ZitadelSignedOut>
        <a href="/login" data-testid="signed-out">
          Sign in
        </a>
      </ZitadelSignedOut>
    </>
  );
});
