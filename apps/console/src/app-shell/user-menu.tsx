import { Link } from "@tanstack/react-router";
import {
  ChevronRight,
  CircleUserRound,
  ExternalLink,
  LogOut,
  type LucideIcon,
  Monitor,
  Moon,
  Sun,
} from "lucide-react";
import { useId, useState } from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { SidebarMenuButton, SidebarMenuItem, useSidebar } from "@/components/ui/sidebar";
import { UserAvatar, avatarSeed, avatarVars } from "@/components/user-avatar";
import { useRootSearch } from "@/features/platform/access";

import { useNavItems } from "./use-nav-items";
import { DOCS_URL } from "@/lib/docs";
import { type ThemePreference, useTheme } from "@/theme";

/** Route prefix of Account settings' pages beside the profile. */
export const SETTINGS_PATH = "/settings";

/** The person's profile, Account settings' first page. */
export const ACCOUNT_PATH = "/account";

/** Marks Account settings' Back to app row, which the account menu hands focus to. */
export const BACK_TO_APP = "data-back-to-app";

/** Marks the account row, which Back to app hands focus back to. */
export const ACCOUNT_ROW = "data-account-row";

/** The signed-in identity as the shell renders it (user-ref vocabulary). */
export interface ShellUser {
  display?: string;
  identifier?: string;
  userId?: string;
}

/** The separators sit flush against the rows, so the default `-mx-1 my-1` comes off. */
const MENU_SEPARATOR = "mx-0 my-0";

/** A group's caption in the menu. */
const MENU_LABEL = "text-xs text-muted-foreground";

/** A one-line row: 32px, the glyph 6px before its label. */
const MENU_ROW = "h-8 gap-1.5";

/** The footer's second line: the email under a name. */
const FOOTER_SECOND_LINE = "truncate text-xs font-light text-muted-foreground";

const THEMES: { value: ThemePreference; label: string; icon: LucideIcon }[] = [
  { value: "system", label: "System", icon: Monitor },
  { value: "light", label: "Light", icon: Sun },
  { value: "dark", label: "Dark", icon: Moon },
];

/**
 * One segment of the theme control: a compact icon-only menu item, filled when
 * chosen; the label names it for screen readers and on hover.
 * Tinted with `foreground` rather than `muted`/`accent`, which on the dark
 * theme are the popover's own colour and would leave the choice invisible.
 */
const THEME_SEGMENT =
  "size-6 justify-center rounded-sm p-0 text-muted-foreground data-[highlighted]:bg-foreground/5 data-[state=checked]:bg-foreground/10 data-[state=checked]:text-foreground";

/**
 * Theme, as a segmented control on one row — System, Light, Dark, drawn as icons. It lives
 * here rather than in the top bar so the bar holds context and search only.
 *
 * The segments are the menu's radio items (`DropdownMenuRadioGroup`, so
 * Radix owns `menuitemradio` and its checked state), not loose buttons: a menu
 * moves focus with the arrow keys and swallows Tab, so only items are
 * reachable from the keyboard. Choosing one keeps the menu open, so the
 * change can be seen and undone in place.
 */
function ThemeRow() {
  const { preference, setPreference } = useTheme();

  return (
    // `px-3`: the clickable rows sit in a `p-1` box with their own `px-2`, so
    // the label lines up with theirs.
    <div className="flex h-10 items-center justify-between gap-2 px-3">
      <span className="text-sm">Theme</span>
      <DropdownMenuRadioGroup
        aria-label="Theme"
        value={preference}
        onValueChange={(value) => setPreference(value as ThemePreference)}
        className="flex gap-0.5 rounded-md border border-foreground/10 p-0.5"
      >
        {THEMES.map((theme) => (
          <DropdownMenuRadioItem
            key={theme.value}
            value={theme.value}
            indicator={false}
            aria-label={theme.label}
            title={theme.label}
            className={THEME_SEGMENT}
            // Choosing keeps the menu open, so the change can be seen and undone.
            onSelect={(event) => event.preventDefault()}
          >
            <theme.icon aria-hidden />
          </DropdownMenuRadioItem>
        ))}
      </DropdownMenuRadioGroup>
    </div>
  );
}

/** The person as the account menu names them, in ADR 058's order. */
function accountName(user?: ShellUser) {
  // The name leads once set, with the email beneath it; until then the email
  // stands alone. A blank name counts as none.
  const display = user?.display?.trim() || undefined;
  const email = user?.identifier;
  return {
    name: display ?? email ?? user?.userId ?? "Signed in",
    second: display && email,
  };
}

/**
 * The avatar an account trigger carries, and the trigger's props: the avatar's
 * colours sweep across the trigger on hover (`.avatar-host`, `styles.css`), and
 * its gradient moves faster while the trigger is hovered or its menu is open.
 */
function useAvatarHost(user?: ShellUser) {
  const seed = avatarSeed(user);
  const [hovered, setHovered] = useState(false);
  const [open, setOpen] = useState(false);
  return {
    image: <UserAvatar seed={seed} fast={hovered || open} />,
    host: {
      style: avatarVars(seed),
      onPointerEnter: () => setHovered(true),
      onPointerLeave: () => setHovered(false),
    },
    onOpenChange: setOpen,
  };
}

/**
 * Footer account entry: the signed-in person, opening the account dropdown to
 * the right of the sidebar (Console ADR 0003). Accounts are not shown while
 * the cloud does not use them (Console ADR 0005 §3).
 */
export function UserMenuItem({ user, onSignOut }: { user?: ShellUser; onSignOut?: () => void }) {
  const { name, second } = accountName(user);
  const avatar = useAvatarHost(user);

  return (
    <SidebarMenuItem>
      <DropdownMenu onOpenChange={avatar.onOpenChange}>
        <DropdownMenuTrigger asChild>
          <SidebarMenuButton
            tooltip={name}
            aria-label={`Account: ${name}`}
            {...{ [ACCOUNT_ROW]: "" }}
            // 50px around two lines of text; the rail's 32px square around
            // the 24px avatar.
            className="avatar-host h-12.5 py-2 pl-2 group-data-[collapsible=icon]:p-1!"
            {...avatar.host}
          >
            {/* 24px in the footer row, generated from the identifier. */}
            {avatar.image}
            {/* Hidden on the rail, so the avatar alone is what centres. */}
            <span className="flex min-w-0 flex-1 flex-col gap-1 group-data-[collapsible=icon]:hidden">
              <span className="truncate text-sm leading-none font-semibold">{name}</span>
              {second && <span className={FOOTER_SECOND_LINE}>{second}</span>}
            </span>
            <ChevronRight
              className="ml-auto text-sidebar-foreground group-data-[collapsible=icon]:hidden"
              aria-hidden
            />
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <AccountMenuContent user={user} onSignOut={onSignOut} />
      </DropdownMenu>
    </SidebarMenuItem>
  );
}

/**
 * The account dropdown, opening to the right of the sidebar's footer row. On
 * a phone the sidebar is a sheet with no room beside it, so the menu opens
 * above the row instead, which sits at the bottom of the sheet.
 *
 * Personal account opens the person's profile in Account settings; under it,
 * the Account settings pages an add-on puts in the menu (the hosted cloud's
 * Billing and Support), so a deployment without them shows none. Then Theme, Documentation and
 * Sign out.
 */
function AccountMenuContent({ user, onSignOut }: { user?: ShellUser; onSignOut?: () => void }) {
  const { isMobile } = useSidebar();
  // Account settings is the root's: it holds the root, not a project (D44).
  const rootSearch = useRootSearch();
  const pages = useNavItems("settings").filter((item) => item.nav.accountMenu);
  const labelId = useId();

  return (
    <DropdownMenuContent
      side={isMobile ? "top" : "right"}
      align="end"
      sideOffset={8}
      className="w-70 border-foreground/10 p-0"
      // A row that opens Account settings takes the account row away with the
      // sidebar's footer: focus goes to Back to app, which stands in its place.
      onCloseAutoFocus={(event) => {
        const back = document.querySelector<HTMLElement>(`[${BACK_TO_APP}]`);
        if (!back) return;
        event.preventDefault();
        back.focus();
      }}
    >
      <DropdownMenuGroup className="p-1" aria-labelledby={labelId}>
        <DropdownMenuLabel id={labelId} className={MENU_LABEL}>
          Personal account
        </DropdownMenuLabel>
        <DropdownMenuItem asChild className="h-8">
          <Link to={ACCOUNT_PATH} search={rootSearch}>
            <CircleUserRound strokeWidth={1.5} aria-hidden />
            <span className="min-w-0 flex-1 truncate">
              {user?.identifier ?? accountName(user).name}
            </span>
            <ChevronRight className="ml-auto" strokeWidth={1.5} aria-hidden />
          </Link>
        </DropdownMenuItem>
      </DropdownMenuGroup>
      <DropdownMenuSeparator className={MENU_SEPARATOR} />
      {pages.length > 0 && (
        <>
          <DropdownMenuGroup className="p-1">
            {pages.map(({ to, nav: { icon: Icon, label } }) => (
              <DropdownMenuItem key={to} asChild className={MENU_ROW}>
                <Link to={to} search={rootSearch}>
                  <Icon strokeWidth={1.5} aria-hidden />
                  {label}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuGroup>
          <DropdownMenuSeparator className={MENU_SEPARATOR} />
        </>
      )}
      <ThemeRow />
      <DropdownMenuSeparator className={MENU_SEPARATOR} />
      <DropdownMenuGroup className="p-1">
        <DropdownMenuItem asChild className={MENU_ROW}>
          <a href={DOCS_URL} target="_blank" rel="noreferrer">
            Documentation
            <ExternalLink className="ml-auto" strokeWidth={1.5} aria-hidden />
          </a>
        </DropdownMenuItem>
      </DropdownMenuGroup>
      <DropdownMenuSeparator className={MENU_SEPARATOR} />
      <DropdownMenuGroup className="p-1">
        <DropdownMenuItem onSelect={() => onSignOut?.()} disabled={!onSignOut} className={MENU_ROW}>
          <LogOut strokeWidth={1.5} aria-hidden />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuGroup>
    </DropdownMenuContent>
  );
}
