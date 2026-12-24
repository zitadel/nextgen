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
 * (`us1 (US)`), none preferred.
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
    <Select value={value ?? ""} onValueChange={onValueChange}>
      <SelectTrigger id={id} className={cn("min-w-0", className)}>
        <SelectValue placeholder="Select a region" />
      </SelectTrigger>
      <SelectContent>
        {residencies.map((residency) => (
          <SelectItem key={residency.id} value={residency.id} textValue={residency.id}>
            {cellLabel(residency.id, residencies)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
