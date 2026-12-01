import { type FileDiff, SCHEMA_DIFF } from "./showcase/company-diff";
import { WINDOW_INSET, Window } from "./window";

// User management's recorded change (showcase/company-diff.ts) as a code
// view: the diff Releases shows you read before a change ships.

/**
 * One file's part of the recorded diff as a code view: kept lines plain,
 * added lines green on their own surface, removed ones struck through in red.
 * Until `added`, the added lines hold their space unseen and a removed line
 * reads as it did before the change. Long lines wrap inside the window.
 */
function DiffView({
  file,
  added,
  small = false,
}: {
  file: FileDiff;
  added: boolean;
  small?: boolean;
}) {
  return (
    <Window title={file.path}>
      <div
        className={`py-3 font-mono leading-5 ${small ? "text-[0.6875rem]" : "text-[0.6875rem] sm:text-xs"}`}
      >
        {file.lines.map((line, index) => {
          const shownAdded = line.kind === "added" && added;
          const shownRemoved = line.kind === "removed" && added;
          return (
            <div
              // biome-ignore lint/suspicious/noArrayIndexKey: the lines of a fixed recording, never reordered
              key={index}
              className={`grid grid-cols-[1.5ch_minmax(0,1fr)] gap-x-2 transition-[opacity,background-color] duration-500 ease-out motion-reduce:transition-none ${WINDOW_INSET} ${
                line.kind === "added"
                  ? shownAdded
                    ? "bg-diff-added-surface text-diff-added"
                    : "opacity-0"
                  : shownRemoved
                    ? "bg-diff-removed-surface text-diff-removed"
                    : "text-(--zl-shiki-foreground)"
              }`}
            >
              <span aria-hidden="true" className="select-none">
                {shownAdded ? "+" : shownRemoved ? "-" : " "}
              </span>
              {/* The indent apart from the text, so a removed line's strike
                  runs under its text only. */}
              <span className="whitespace-pre-wrap break-words">
                {/^\s*/.exec(line.text)?.[0]}
                <span className={shownRemoved ? "line-through" : ""}>{line.text.trimStart()}</span>
              </span>
            </div>
          );
        })}
      </div>
    </Window>
  );
}

/**
 * The user schema's part of the diff alone, its lines added; `small` where it
 * shares a row with another window, so its longest line still fits.
 */
export function SchemaDiff({ small = false }: { small?: boolean }) {
  return <DiffView file={SCHEMA_DIFF} added small={small} />;
}
