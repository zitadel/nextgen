import { createFileRoute } from "@tanstack/react-router";
import { Monitor, Paintbrush, Smartphone } from "lucide-react";
import { useState } from "react";
import {
  LoginPreview,
  type PreviewJourney,
  type PreviewState,
} from "@/features/branding/components/login-preview";
import { PreviewStage } from "@/features/branding/components/preview-stage";
import { SettingsPanel } from "@/features/branding/components/settings-panel";
import { ResourceTitle } from "@/components/resource-list";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { BrandingRevision } from "@/features/branding/branding-palette";
import { fetchLatestBranding } from "@/features/branding/api";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { Page } from "@/components/layout";
import {
  JOURNEYS,
  type PreviewTheme,
  STATE_LABELS,
  THEMES,
  revisionSide,
  unpublishedSide,
} from "@/features/branding/preview-options";

export const Route = createFileRoute("/_authed/branding/")({
  // Right after Login flows, whose screens it styles, as the design's
  // single-level sidebar places it.
  staticData: {
    view: "none",
    scope: "project",
    nav: { label: "Branding", order: 8, icon: Paintbrush },
  },
  loaderDeps: projectScopeDeps,
  loader: async ({ deps }) => {
    // A project that has never published branding has no revision, and the
    // panel then shows the maintained defaults.
    const revision = await fetchLatestBranding(requireProjectScope(deps.project));
    return { revision: revision ?? ({} as BrandingRevision) };
  },
  component: BrandingScreen,
});

function BrandingScreen() {
  const { revision } = Route.useLoaderData();
  const [journey, setJourney] = useState<PreviewJourney>("register");
  const [theme, setTheme] = useState<PreviewTheme>("revision");
  const [state, setState] = useState<PreviewState>("default");
  // The states that show the served step differently from `default`, and the
  // screen they were reported for. A step with no required field has nothing
  // to flag, so "Validation errors" is not offered for it.
  const [served, setServed] = useState<{ journey: PreviewJourney; states: PreviewState[] } | null>(
    null,
  );
  const [narrow, setNarrow] = useState(false);

  // Until the step on screen has arrived, every state is offered.
  const states = served?.journey === journey ? served.states : null;
  // Derived rather than corrected in state: a pick this step cannot show
  // previews the default, and comes back when a step that can show it is served.
  const activeState = states && !states.includes(state) ? "default" : state;
  // Derived like `activeState`: a side this revision does not publish is not
  // offered, and a pick of it previews the revision's own until one does.
  const unpublished = unpublishedSide(revision);
  const activeTheme = theme === unpublished ? "revision" : theme;
  const ActiveThemeIcon = THEMES[activeTheme].icon;

  return (
    <Page fill>
      <ResourceTitle>Branding</ResourceTitle>

      {/* One card holds the controls and what they change. Its stroke is an
          outline over the content, so 1px of padding keeps the toolbar's
          rule and the panel's divider inside it. It never goes below the
          toolbar and the preview's minimum, so a short window scrolls the
          page instead of clipping them. */}
      <Card className="mt-3 gap-0 overflow-hidden p-px shadow-xs lg:min-h-[calc(32rem+3.5rem+2px)] lg:flex-1">
        {/* Two rows on a phone, one on a desktop: the tabs with the environment
            buttons edge-aligned, then the state selector, which is too wide to
            share the tabs' row at that width. The separator only exists inline. */}
        <div className="flex flex-col gap-2 border-b border-border px-3 py-2.5 lg:h-14 lg:shrink-0 lg:flex-row lg:items-center lg:gap-1 lg:py-0">
          <div className="flex flex-wrap items-center gap-x-1 gap-y-2 lg:flex-1">
            <Tabs value={journey} onValueChange={(value) => setJourney(value as PreviewJourney)}>
              <TabsList>
                {JOURNEYS.map((entry) => (
                  <TabsTrigger key={entry.id} value={entry.id}>
                    {entry.label}
                  </TabsTrigger>
                ))}
              </TabsList>
            </Tabs>
            {/* After the tabs, as the design orders the row: screen, then state. */}
            <div className="order-last flex basis-full items-center gap-1 sm:order-none sm:basis-auto">
              {/* The vertical variant sets h-full, which wins over a plain h-5 and
                  collapses to nothing in a centred row, so the height is forced. */}
              <Separator orientation="vertical" className="hidden h-5! lg:block" />
              <Select
                value={activeState}
                onValueChange={(value) => setState(value as PreviewState)}
              >
                <SelectTrigger aria-label="Previewed state" variant="ghost">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper" sideOffset={4}>
                  {Object.entries(STATE_LABELS).map(([id, label]) => (
                    <SelectItem
                      key={id}
                      value={id}
                      disabled={states !== null && !states.includes(id as PreviewState)}
                    >
                      State: {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="ml-auto flex items-center gap-1">
              {/* One name in both states: `aria-pressed` says which is on. */}
              <Button
                variant="outline"
                size="icon"
                aria-label="Phone width"
                title="Phone width"
                aria-pressed={narrow}
                onClick={() => setNarrow((value) => !value)}
              >
                {narrow ? <Smartphone /> : <Monitor />}
              </Button>
              {/* A menu rather than a cycling button: three sides behind one
                  glyph left the operator guessing which one was on screen. */}
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    variant="outline"
                    size="icon"
                    aria-label={`Previewed theme: ${THEMES[activeTheme].label}`}
                    title={`Theme: ${THEMES[activeTheme].label}`}
                  >
                    <ActiveThemeIcon />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuLabel>Previewed theme</DropdownMenuLabel>
                  <DropdownMenuRadioGroup
                    value={activeTheme}
                    onValueChange={(value) => setTheme(value as PreviewTheme)}
                  >
                    {Object.entries(THEMES).map(([id, entry]) => (
                      <DropdownMenuRadioItem key={id} value={id} disabled={id === unpublished}>
                        <entry.icon aria-hidden />
                        {entry.label}
                        {/* What a visitor gets, and why a side is not offered. Muted
                            text fails contrast on the highlighted row's accent, so
                            the hint takes the row's colour there. */}
                        {(id === "revision" || id === unpublished) && (
                          <span className="ml-auto pl-4 text-xs text-muted-foreground in-data-highlighted:text-accent-foreground">
                            {id === "revision" ? revisionSide(revision) : "Not published"}
                          </span>
                        )}
                      </DropdownMenuRadioItem>
                    ))}
                  </DropdownMenuRadioGroup>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>
        </div>

        {/* The panel is long and the preview is content-sized, so the row takes
            what the card leaves under the toolbar (`Page fill`, `flex-1`) and
            the panel scrolls inside it. Otherwise the grid stretches the
            preview to the panel's full length, and a fixed `100vh` offset
            overflows whenever the chrome above changes.
            301px is the divider and the 300 the panel's rows are laid out in.
            Stacked, the one column is the card's width and no wider, so a
            preview that needs more scrolls inside its stage. */}
        <div className="grid grid-cols-[minmax(0,1fr)] lg:min-h-0 lg:flex-1 lg:grid-cols-[minmax(0,1fr)_301px]">
          <PreviewStage className="flex min-h-[29rem] overflow-auto bg-card p-6 transition-colors duration-300 lg:min-h-[32rem]">
            {(onGround) => (
              // The widget is content-sized, so the preview constrains the width
              // rather than the element: that is what an embedding page does.
              // Centred by auto margins, not the stage's alignment: a step
              // taller than the stage (an error banner) then starts at its top
              // and scrolls, instead of spilling above where it cannot.
              // Phone width is the card on a 375px screen, less the login page's
              // padding either side (`--zl-spacing-6` below 48rem). The card
              // stops at its own 384px maximum, so a phone frame must be
              // narrower than that to show any change.
              <div
                className={
                  narrow
                    ? "m-auto w-[calc(375px-2*var(--zl-spacing-6))] max-w-full"
                    : "m-auto w-full max-w-lg"
                }
              >
                <LoginPreview
                  journey={journey}
                  theme={activeTheme}
                  state={activeState}
                  onStates={(next) => setServed({ journey, states: next })}
                  onGround={onGround}
                />
              </div>
            )}
          </PreviewStage>

          <div className="min-h-0 border-t border-border lg:border-t-0 lg:border-l">
            <SettingsPanel revision={revision} />
          </div>
        </div>
      </Card>
    </Page>
  );
}
