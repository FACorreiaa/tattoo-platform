import type { ReactElement } from "react";
import { useCallback } from "react";

import { cn } from "@/lib/cn.ts";
import { formatCents } from "@/lib/euros.ts";
import { formatDuration } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { Button } from "@/ui/Button.tsx";

import type { Service } from "./serviceQueries.ts";
import { editButtonId } from "./useOpenService.ts";

/** The price, "desde" when it is a starting price, the duration, and the deposit when there is one. */
function facts({ priceCents, priceFrom, durationMinutes, depositCents }: Service): string {
  const amount = formatCents(priceCents);
  return [
    priceFrom ? m.services_price_from({ amount }) : amount,
    formatDuration(durationMinutes),
    ...(depositCents === 0 ? [] : [m.services_deposit({ amount: formatCents(depositCents) })]),
  ].join(" · ");
}

interface ServiceRowProps {
  service: Service;
  /** Opens the service's form in place of the row; without it there is no button. */
  onEdit?: ((serviceId: string) => void) | undefined;
  /** Another form is open: its edits come first. */
  isLocked?: boolean;
}

/** One service: its name and facts, and "Editar" for the owner. */
function ServiceRow({ service, onEdit, isLocked = false }: ServiceRowProps): ReactElement {
  const { id, name, archived, bookableOnline } = service;
  const edit = useCallback(() => {
    onEdit?.(id);
  }, [id, onEdit]);
  return (
    <li className="flex min-h-14 items-center gap-4 border-b border-border py-3" data-testid="service-row">
      <div className="flex min-w-0 flex-1 flex-col items-start gap-1">
        <span className={cn("text-base font-medium wrap-anywhere", archived && "text-muted-foreground")}>{name}</span>
        <span className="text-sm text-muted-foreground tabular-nums">{facts(service)}</span>
        {bookableOnline && !archived ? <Badge>{m.services_online()}</Badge> : undefined}
      </div>
      {onEdit === undefined ? undefined : (
        <Button id={editButtonId(id)} aria-label={m.services_edit_named({ name })} isDisabled={isLocked} onPress={edit}>
          {m.services_edit()}
        </Button>
      )}
    </li>
  );
}

export { ServiceRow };
