import { CopyableValue } from "@/components/copyable-value";
import { DETAIL_VALUE_EMPTY, DetailSection } from "@/components/detail-page";
import {
  PANEL_BODY_CELL_INSET,
  PANEL_HEAD_CELL_INSET,
  PANEL_TABLE_FIXED,
} from "@/components/typography";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import type { Passkey } from "@/features/authentication/model";
import { formatDate } from "@/lib/date";
import { cn } from "@/lib/utils";

const HEAD = cn(PANEL_HEAD_CELL_INSET, "h-11");
const CELL = PANEL_BODY_CELL_INSET;

/**
 * The passkeys a user registered, newest first: the name it was given, its ID
 * and when it was registered. A passkey is stored once its registration's
 * attestation verifies, so `created_at` is when it was registered.
 */
export function UserPasskeys({ passkeys }: { passkeys: Passkey[] | undefined }) {
  return (
    <DetailSection
      title="Passkeys"
      titleId="user-passkeys"
      role="region"
      aria-labelledby="user-passkeys"
    >
      {passkeys === undefined || passkeys.length === 0 ? (
        <p className={DETAIL_VALUE_EMPTY}>
          {passkeys ? "No passkeys registered." : "Could not be loaded"}
        </p>
      ) : (
        // Fixed columns in the design's proportions, so a long name widens
        // nothing: it truncates in its cell. Narrower than other panel tables,
        // as the design scrolls it at 390px: the ID is cut in the middle first.
        <Table className={cn(PANEL_TABLE_FIXED, "min-w-[32rem]")}>
          <TableHeader>
            <TableRow className="border-border hover:bg-transparent">
              <TableHead className={cn(HEAD, "w-[41%]")}>Name</TableHead>
              <TableHead className={cn(HEAD, "w-[29%]")}>Passkey ID</TableHead>
              <TableHead className={HEAD}>Registered</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {newestFirst(passkeys).map((passkey) => (
              <TableRow key={passkey.id} className="border-border hover:bg-transparent">
                <TableCell
                  className={cn(CELL, "truncate font-medium text-foreground")}
                  title={passkey.name}
                >
                  {passkey.name}
                </TableCell>
                <TableCell className={CELL}>
                  <CopyableValue text={passkey.id} label={`Copy passkey ID ${passkey.id}`} id />
                </TableCell>
                <TableCell className={cn(CELL, "text-foreground")}>
                  <time dateTime={passkey.created_at}>{formatDate(passkey.created_at)}</time>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </DetailSection>
  );
}

function newestFirst(passkeys: Passkey[]): Passkey[] {
  return [...passkeys].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at));
}
