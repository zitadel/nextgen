import { CircleHelp, Maximize2, Minimize2, Minus, Plus } from "lucide-react";
import {
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { flushSync } from "react-dom";
import { brandingDeclarations, resolveLogoUrl } from "@zitadel/components";

import { CARD_ACTION_BUTTON, DetailSection } from "@/components/detail-page";
import { OVERLINE, SECTION_HEADING } from "@/components/typography";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Separator } from "@/components/ui/separator";
import type { BrandingRevision } from "@/features/branding/branding-palette";
import { useDocumentTheme } from "@/hooks/use-document-theme";
import { useDragToPan } from "@/hooks/use-drag-to-pan";
import { useWheel } from "@/hooks/use-wheel";
import { cn } from "@/lib/utils";

import {
  type CanvasEdgeKind,
  type CanvasHighlight,
  type CardSize,
  type FlowCanvasLayout,
  highlightStep,
  layoutFlowCanvas,
  sameCardSizes,
} from "@/features/flow-definitions/canvas";
import {
  ZOOM_STEP,
  anchoredScroll,
  canPan,
  clampZoom,
  fitZoom,
  openZoom,
  wheelZoom,
} from "@/features/flow-definitions/canvas-viewport";
import type { FlowDefinition } from "@/features/flow-definitions/model";
import { StepCard } from "./step-card";

const EDGE_KINDS: CanvasEdgeKind[] = ["action", "outcome", "purpose"];

/** The design's `flow/action`, `flow/outcome` and `flow/purpose`. */
const EDGE_TONE: Record<CanvasEdgeKind, string> = {
  action: "text-muted-foreground",
  outcome: "text-flow-outcome",
  purpose: "text-muted-foreground",
};

const EDGE_DASH = "4 3";

const LEGEND: { kind: CanvasEdgeKind; text: string }[] = [
  { kind: "action", text: "Action" },
  { kind: "outcome", text: "Outcome" },
  { kind: "purpose", text: "Purpose" },
];

/** A badge on the canvas: a purpose, or a connector's label. Filled, so the line stops behind it. */
const CANVAS_BADGE = "absolute bg-background font-mono font-normal";

const DIM = "transition-opacity motion-reduce:transition-none";

/** The canvas's 16px dot grid, fixed behind the diagram at any zoom. */
const DOT_GRID =
  "bg-background bg-[radial-gradient(var(--color-border)_1px,transparent_1px)] bg-size-[16px_16px]";

/**
 * A zoom level, or the level that fits the canvas in whatever viewport shows
 * it. `open` is how full screen starts: fitted, but never too small to read.
 */
type ZoomSetting = number | "fit" | "open";

/**
 * The definition drawn read-only: a card per step sketching its screen in the
 * project's branding, a connector per transition. It opens fitted and stays
 * fitted as the viewport changes, until a zoom is chosen; full screen lifts it
 * over the app shell, fitted where that stays readable.
 */
export function FlowCanvas({
  definition,
  name,
  branding,
}: {
  definition: FlowDefinition;
  name: string;
  branding?: BrandingRevision;
}) {
  const [sizes, setSizes] = useState<Record<string, CardSize>>({});
  const canvas = useMemo(() => layoutFlowCanvas(definition, sizes), [definition, sizes]);
  const [full, setFull] = useState(false);
  const [setting, setSetting] = useState<ZoomSetting>("fit");
  const [view, setView] = useState({ width: 0, height: 0 });
  const zoom =
    setting === "fit"
      ? fitZoom(view, canvas)
      : setting === "open"
        ? openZoom(view, canvas)
        : setting;
  const toggle = useRef<HTMLButtonElement>(null);
  const exit = useRef<HTMLButtonElement>(null);

  const onMeasure = useCallback((next: Record<string, CardSize>) => {
    setSizes((current) => (sameCardSizes(current, next) ? current : next));
  }, []);
  const onFull = (open: boolean) => {
    setFull(open);
    setSetting(open ? "open" : "fit");
  };

  // Ctrl or ⌘ with the wheel, and a trackpad pinch, zoom around the pointer;
  // a plain wheel scrolls, the page once the canvas has nothing left to scroll.
  const onWheel = (event: WheelEvent) => {
    if (!(event.ctrlKey || event.metaKey)) return;
    const element = event.currentTarget as HTMLElement;
    event.preventDefault();
    const to = wheelZoom(zoom, event);
    if (to === zoom) return;
    const box = element.getBoundingClientRect();
    const scroll = anchoredScroll(
      { left: element.scrollLeft, top: element.scrollTop },
      { x: event.clientX - box.left, y: event.clientY - box.top },
      view,
      canvas,
      zoom,
      to,
    );
    // The sizer has to grow before the new offsets fit inside it.
    flushSync(() => setSetting(to));
    element.scrollLeft = scroll.left;
    element.scrollTop = scroll.top;
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const next =
      event.key === "+" || event.key === "="
        ? clampZoom(zoom + ZOOM_STEP)
        : event.key === "-" || event.key === "_"
          ? clampZoom(zoom - ZOOM_STEP)
          : event.key === "0"
            ? "fit"
            : undefined;
    if (next === undefined) return;
    event.preventDefault();
    setSetting(next);
  };

  const zoomControls = <ZoomControls zoom={zoom} onZoom={setSetting} />;
  const stage = (
    <Viewport
      canvas={canvas}
      zoom={zoom}
      onWheel={onWheel}
      onKeyDown={full ? undefined : onKeyDown}
      onResize={setView}
      pannable={canPan(view, canvas, zoom)}
      branding={branding}
      onMeasure={onMeasure}
      className={full ? "min-h-0 flex-1" : STAGE}
    />
  );

  return (
    <DetailSection
      title="Flow diagram"
      rule={false}
      action={
        <div className="flex items-center gap-1">
          {/* A phone has no room for them: its diagram is a preview that opens full screen. */}
          <div className="max-sm:hidden">{zoomControls}</div>
          <Button
            ref={toggle}
            variant="outline"
            size="sm"
            className={cn(CARD_ACTION_BUTTON, "max-sm:size-8 max-sm:px-0")}
            onClick={() => onFull(true)}
          >
            <Maximize2 aria-hidden />
            <span className="max-sm:sr-only">Full screen</span>
          </Button>
        </div>
      }
    >
      {/* The stage moves into the dialog; an empty box of its height keeps the page from jumping. */}
      {full ? <div className={STAGE} /> : stage}
      <div className="flex min-h-8 items-center justify-between gap-3">
        <Legend />
        <ControlsHelp />
      </div>
      <Dialog open={full} onOpenChange={onFull}>
        <DialogContent
          showCloseButton={false}
          fullScreen
          aria-describedby={undefined}
          onKeyDown={onKeyDown}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            exit.current?.focus();
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            toggle.current?.focus();
          }}
        >
          <div className="flex h-14 shrink-0 items-center gap-2 border-b pr-4 pl-6">
            <DialogTitle className={cn(SECTION_HEADING, "mr-auto truncate")}>{name}</DialogTitle>
            <Legend className="mr-2 max-md:hidden" />
            <ControlsHelp />
            {/* On a phone the header keeps the title and the way out, and the
                zoom floats over the canvas's corner instead, above its cards. */}
            <div className="max-sm:fixed max-sm:right-4 max-sm:bottom-4 max-sm:z-10 max-sm:rounded-lg max-sm:border max-sm:bg-card max-sm:p-1.5">
              {zoomControls}
            </div>
            <DialogClose asChild>
              <Button ref={exit} variant="outline" size="sm" className={CARD_ACTION_BUTTON}>
                <Minimize2 aria-hidden />
                Exit full screen
              </Button>
            </DialogClose>
          </div>
          {stage}
        </DialogContent>
      </Dialog>
    </DetailSection>
  );
}

/**
 * The canvas in its card: half as tall as it is wide, as a flow runs, up to
 * the design's 514px and never under a phone's 196px preview.
 */
const STAGE = "aspect-[2/1] max-h-128.5 min-h-49 w-full rounded-md";

function ZoomControls({ zoom, onZoom }: { zoom: number; onZoom: (zoom: ZoomSetting) => void }) {
  return (
    <div className="flex items-center gap-1">
      <Button
        variant="outline"
        size="icon-sm"
        aria-label="Zoom out"
        onClick={() => onZoom(clampZoom(zoom - ZOOM_STEP))}
      >
        <Minus aria-hidden />
      </Button>
      <output
        aria-label="Zoom"
        className="min-w-9 text-center text-xs text-muted-foreground tabular-nums"
      >
        {Math.round(zoom * 100)}%
      </output>
      <Button
        variant="outline"
        size="icon-sm"
        aria-label="Zoom in"
        onClick={() => onZoom(clampZoom(zoom + ZOOM_STEP))}
      >
        <Plus aria-hidden />
      </Button>
      <Button
        variant="outline"
        size="sm"
        className={CARD_ACTION_BUTTON}
        onClick={() => onZoom("fit")}
      >
        Fit
      </Button>
    </div>
  );
}

/**
 * Scrolls both ways, and pans by drag when the canvas overflows. Reports its
 * own size, so the canvas can fit it, and each card's measured size, so the
 * layout places cards by their real height.
 */
function Viewport({
  canvas,
  zoom,
  onWheel,
  onKeyDown,
  onResize,
  pannable,
  branding,
  onMeasure,
  className,
}: {
  canvas: FlowCanvasLayout;
  zoom: number;
  onWheel: (event: WheelEvent) => void;
  onKeyDown?: (event: KeyboardEvent) => void;
  onResize: (size: { width: number; height: number }) => void;
  pannable: boolean;
  branding?: BrandingRevision;
  onMeasure: (sizes: Record<string, CardSize>) => void;
  className: string;
}) {
  // Its own ref: the card's viewport and the dialog's are mounted in turn.
  const viewport = useRef<HTMLElement>(null);
  const dragging = useDragToPan(viewport);
  useWheel(viewport, onWheel);
  const side = useDocumentTheme();
  const variables = useMemo(() => brandingDeclarations(branding, side), [branding, side]);
  const logo = resolveLogoUrl(branding, side);
  // Hover wins while it lasts; leaving a card falls back to the focused step.
  const [hovered, setHovered] = useState<string | null>(null);
  const [focused, setFocused] = useState<string | null>(null);
  const highlighted = hovered ?? focused;
  const highlight = useMemo(
    () => (highlighted ? highlightStep(canvas, highlighted) : null),
    [canvas, highlighted],
  );
  const cards = useRef(new Map<string, HTMLElement>());

  // Reported before the first paint, so the canvas is never drawn at a zoom
  // fitted to no viewport or to the one it just left.
  useLayoutEffect(() => {
    const element = viewport.current;
    if (!element) return;
    const report = () => onResize({ width: element.clientWidth, height: element.clientHeight });
    report();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(report);
    observer.observe(element);
    return () => observer.disconnect();
  }, [onResize]);

  // Cards are measured once laid out and again whenever one resizes (fonts and
  // the logo land after the first paint); the observer reports each on observe.
  useLayoutEffect(() => {
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => {
      const next: Record<string, CardSize> = {};
      for (const [name, element] of cards.current) {
        // Not laid out (a hidden ancestor) reads zero: keep the estimate.
        if (element.offsetHeight === 0) continue;
        const ports: Record<string, number> = {};
        for (const control of element.querySelectorAll<HTMLElement>("[data-port]")) {
          const port = control.dataset.port;
          if (port) ports[port] = control.offsetTop + control.offsetHeight / 2;
        }
        next[name] = { height: element.offsetHeight, ports };
      }
      if (Object.keys(next).length > 0) onMeasure(next);
    });
    for (const element of cards.current.values()) observer.observe(element);
    return () => observer.disconnect();
  }, [canvas.cards, onMeasure]);

  return (
    <section
      ref={viewport}
      // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region needs focus to scroll and to take zoom keys
      tabIndex={0}
      aria-label="Flow diagram"
      onKeyDown={onKeyDown}
      className={cn(
        "grid overflow-auto outline-none focus-visible:ring-2",
        DOT_GRID,
        pannable && (dragging ? "cursor-grabbing select-none" : "cursor-grab"),
        className,
      )}
    >
      {/* Auto margins in a grid centre what fits and start what overflows, so both ends stay reachable. */}
      <div className="m-auto" style={{ width: canvas.width * zoom, height: canvas.height * zoom }}>
        <div
          className="relative origin-top-left"
          style={{ width: canvas.width, height: canvas.height, transform: `scale(${zoom})` }}
        >
          <Edges canvas={canvas} highlight={highlight} />
          {canvas.edges.map(
            (edge) =>
              edge.label &&
              edge.labelAt && (
                <Badge
                  key={edge.id}
                  aria-hidden
                  variant="outline"
                  className={cn(
                    CANVAS_BADGE,
                    "-translate-x-1/2 -translate-y-1/2",
                    edge.kind === "outcome" && "border-flow-outcome text-flow-outcome",
                    DIM,
                    highlight && !highlight.edges.has(edge.id) && "opacity-15",
                  )}
                  style={{ left: edge.labelAt.x, top: edge.labelAt.y }}
                >
                  {edge.label}
                </Badge>
              ),
          )}
          {canvas.pills.map((pill) => (
            <div
              key={pill.purpose}
              className={cn(
                "absolute",
                DIM,
                highlight && !highlight.nodes.has(pill.id) && "opacity-15",
              )}
              style={{ left: pill.x, top: pill.y, width: pill.width, height: pill.height }}
            >
              <span className={cn(OVERLINE, "absolute bottom-full left-0 text-muted-foreground")}>
                Purpose
              </span>
              <Badge variant="outline" className={cn(CANVAS_BADGE, "inset-0 h-auto w-auto")}>
                {pill.purpose}
              </Badge>
            </div>
          ))}
          {canvas.cards.map((card) => (
            <StepCard
              key={card.name}
              card={card}
              logo={logo}
              style={variables}
              dimmed={highlight !== null && !highlight.nodes.has(card.name)}
              onHover={setHovered}
              onFocusChange={setFocused}
              ref={(element) => {
                if (element) cards.current.set(card.name, element);
                else cards.current.delete(card.name);
              }}
            />
          ))}
        </div>
      </div>
    </section>
  );
}

function Edges({
  canvas,
  highlight,
}: {
  canvas: FlowCanvasLayout;
  highlight: CanvasHighlight | null;
}) {
  return (
    <svg
      aria-hidden
      className="absolute inset-0"
      width={canvas.width}
      height={canvas.height}
      viewBox={`0 0 ${canvas.width} ${canvas.height}`}
    >
      <defs>
        {EDGE_KINDS.map((kind) => (
          // 10 by 8 whatever the line's weight, its tip on the card's edge.
          <marker
            key={kind}
            id={`flow-arrow-${kind}`}
            viewBox="0 0 10 8"
            refX="10"
            refY="4"
            markerUnits="userSpaceOnUse"
            markerWidth="10"
            markerHeight="8"
            orient="auto"
          >
            <path d="M0,0 L10,4 L0,8 Z" className={cn("fill-current", EDGE_TONE[kind])} />
          </marker>
        ))}
      </defs>
      {canvas.edges.map((edge) => (
        <path
          key={edge.id}
          d={edge.path}
          fill="none"
          stroke="currentColor"
          strokeWidth={1}
          strokeDasharray={edge.kind === "purpose" ? EDGE_DASH : undefined}
          markerEnd={`url(#flow-arrow-${edge.kind})`}
          className={cn(
            EDGE_TONE[edge.kind],
            DIM,
            highlight && !highlight.edges.has(edge.id) && "opacity-15",
          )}
        />
      ))}
    </svg>
  );
}

/** The key to the three connectors, each sample ending in its arrowhead. */
function Legend({ className }: { className?: string }) {
  return (
    <div
      className={cn(
        "flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-muted-foreground",
        className,
      )}
    >
      {LEGEND.map(({ kind, text }) => (
        <span key={kind} className="inline-flex items-center gap-1.5">
          <svg aria-hidden width="28" height="8" className={EDGE_TONE[kind]}>
            <line
              x1="0"
              y1="4"
              x2="20"
              y2="4"
              stroke="currentColor"
              strokeWidth={1}
              strokeDasharray={kind === "purpose" ? EDGE_DASH : undefined}
            />
            <path d="M18,0 L28,4 L18,8 Z" fill="currentColor" />
          </svg>
          {text}
        </span>
      ))}
    </div>
  );
}

/** How long the pointer may be off the button and the card before the help closes. */
const HELP_LINGER = 150;

/**
 * What the canvas responds to, behind the `?` beside the legend. Opens on a
 * click or tap and stays until dismissed; a mouse also opens it by hovering,
 * for as long as it stays over the button or the card.
 */
function ControlsHelp() {
  const [pinned, setPinned] = useState(false);
  const [hovered, setHovered] = useState(false);
  const leaving = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(leaving.current), []);
  // Only a click moves focus to the help; a pointer passing over it leaves
  // focus where it is, so the canvas keeps its zoom keys.
  const tookFocus = useRef(false);

  const hover = {
    onPointerEnter: (event: ReactPointerEvent) => {
      if (event.pointerType !== "mouse") return;
      clearTimeout(leaving.current);
      setHovered(true);
    },
    onPointerLeave: () => {
      clearTimeout(leaving.current);
      leaving.current = setTimeout(() => setHovered(false), HELP_LINGER);
    },
  };

  return (
    <Popover
      open={pinned || hovered}
      onOpenChange={(open) => {
        // The button pins by its own click, so only a dismissal arrives here.
        if (open) return;
        setPinned(false);
        setHovered(false);
      }}
    >
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          className="shrink-0 text-muted-foreground"
          aria-label="Canvas controls"
          onClick={(event) => {
            // A click while a hover holds it open keeps it open; the next closes it.
            event.preventDefault();
            setPinned(!pinned);
            if (pinned) setHovered(false);
            else tookFocus.current = true;
          }}
          {...hover}
        >
          <CircleHelp aria-hidden />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        side="top"
        align="end"
        sideOffset={8}
        collisionPadding={16}
        aria-label="Controls"
        className="flex w-72 flex-col gap-3 rounded-lg text-xs"
        onOpenAutoFocus={(event) => {
          if (pinned) tookFocus.current = true;
          else event.preventDefault();
        }}
        onCloseAutoFocus={(event) => {
          if (!tookFocus.current) event.preventDefault();
          tookFocus.current = false;
        }}
        {...hover}
      >
        <h3 className="leading-none">Controls</h3>
        {/* `border` and `muted` are the popover's own fill in dark mode. */}
        <Separator className="bg-foreground/10" />
        <dl className="flex flex-col gap-2 **:data-[slot=kbd]:bg-foreground/10 **:data-[slot=kbd]:text-foreground">
          <ControlRow label="Highlight transitions">Hover or focus a step</ControlRow>
          <ControlRow label="Zoom">
            <Kbd>⌘</Kbd>/<Kbd>Ctrl</Kbd>+ Scroll
          </ControlRow>
          <ControlRow label="Zoom in / out">
            <Kbd>+</Kbd>
            <Kbd>−</Kbd>
          </ControlRow>
          <ControlRow label="Reset zoom">
            <Kbd>0</Kbd>
          </ControlRow>
        </dl>
      </PopoverContent>
    </Popover>
  );
}

function ControlRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex h-5 items-center justify-between gap-4">
      <dt>{label}</dt>
      <dd className="flex items-center gap-1 text-muted-foreground">{children}</dd>
    </div>
  );
}
