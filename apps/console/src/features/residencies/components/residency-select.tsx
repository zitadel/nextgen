import { Badge } from "@/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";

import { cellLabel, type Residency } from "@/features/residencies/model";

/**
 * A choice of the deployment's cells, each by its id and jurisdiction
 * (`us1 (US)`), the platform's built-in one marked `Default`. Shared by the
 * new project's residency and a team's default residency.
 */
export function ResidencySelect({
  id,
  residencies,
  value,
  onValueChange,
  className,
}: {
  /** The trigger's id, which its label names. */
  id: string;
  residencies: readonly Residency[];
  value: string | undefined;
  onValueChange: (residency: string) => void;
  className?: string;
}) {
  return (
    <Select value={value} onValueChange={onValueChange}>
      <SelectTrigger id={id} className={cn("min-w-0", className)}>
        <SelectValue placeholder="Select a region" />
      </SelectTrigger>
      <SelectContent>
        {residencies.map((residency) => (
          <SelectItem key={residency.id} value={residency.id} textValue={residency.id}>
            {cellLabel(residency.id, residencies)}
            {residency.default && (
              <Badge variant="secondary" className="bg-foreground/25">
                Default
              </Badge>
            )}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
