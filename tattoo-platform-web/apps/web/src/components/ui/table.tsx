import * as React from "react";

import { cn } from "@/lib/cn.ts";

// Ours: body text is `text-base` (16 px, DESIGN.md), not upstream's `text-sm`.
function Table({ className, ...props }: React.ComponentProps<"table">) {
  return (
    <div data-slot="table-container" className="relative w-full overflow-x-auto">
      <table data-slot="table" className={cn("w-full caption-bottom text-base", className)} {...props} />
    </div>
  );
}

// Ours: the header's rule is `border-input`, the stronger line, since it is the table's only boundary.
function TableHeader({ className, ...props }: React.ComponentProps<"thead">) {
  return <thead data-slot="table-header" className={cn("[&_tr]:border-b [&_tr]:border-input", className)} {...props} />;
}

function TableBody({ className, ...props }: React.ComponentProps<"tbody">) {
  return <tbody data-slot="table-body" className={cn("[&_tr:last-child]:border-0", className)} {...props} />;
}

// Ours: the footer is `bg-card`, a contract surface, not upstream's half-transparent `bg-muted/50`.
function TableFooter({ className, ...props }: React.ComponentProps<"tfoot">) {
  return (
    <tfoot
      data-slot="table-footer"
      className={cn("border-t border-border bg-card font-medium [&>tr]:last:border-b-0", className)}
      {...props}
    />
  );
}

// Ours: a hovered row is `bg-card` (DESIGN.md §3: "table rows on hover"), with the motion tokens; a
// selected row stays `bg-muted`. Upstream's `bg-muted/50` is not a contract surface.
function TableRow({ className, ...props }: React.ComponentProps<"tr">) {
  return (
    <tr
      data-slot="table-row"
      className={cn(
        "border-b border-border transition-colors duration-fast ease-out hover:bg-card has-aria-expanded:bg-card data-[state=selected]:bg-muted",
        className,
      )}
      {...props}
    />
  );
}

// Ours: 44 px tall (`h-11`), `text-sm` labels in `muted-foreground`, and `text-start` for any writing
// direction. Upstream's checkbox nudge (an arbitrary `translate-y-[2px]`) is dropped: our checkbox
// sits in a 44 px target and needs none.
function TableHead({ className, ...props }: React.ComponentProps<"th">) {
  return (
    <th
      data-slot="table-head"
      className={cn(
        "h-11 px-3 text-start align-middle text-sm font-medium whitespace-nowrap text-muted-foreground",
        className,
      )}
      {...props}
    />
  );
}

// Ours: a row is at least 44 px (`h-11`), so a link or button in a cell keeps its target; the
// checkbox nudge is dropped, as in `TableHead`.
function TableCell({ className, ...props }: React.ComponentProps<"td">) {
  return (
    <td data-slot="table-cell" className={cn("h-11 px-3 py-2 align-middle whitespace-nowrap", className)} {...props} />
  );
}

function TableCaption({ className, ...props }: React.ComponentProps<"caption">) {
  return (
    <caption data-slot="table-caption" className={cn("mt-4 text-sm text-muted-foreground", className)} {...props} />
  );
}

export { Table, TableBody, TableCaption, TableCell, TableFooter, TableHead, TableHeader, TableRow };
