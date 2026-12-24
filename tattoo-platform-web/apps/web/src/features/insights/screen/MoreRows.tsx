import type { ReactElement } from "react";
import { useId } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

interface MoreRowsProps {
  isOpen: boolean;
  onToggle: () => void;
  /** The id of the list's heading: it completes the button's name, as every list on the screen has one. */
  headingId: string;
}

/**
 * "Ver mais" and "Ver menos" under a list. The button stays where it is, so focus does too; its
 * padding is the table's, so its words line up with the rows.
 */
function MoreRows({ isOpen, onToggle, headingId }: MoreRowsProps): ReactElement {
  const id = useId();
  return (
    <Button
      id={id}
      variant="link"
      className="self-start px-3"
      aria-expanded={isOpen}
      aria-labelledby={`${id} ${headingId}`}
      onPress={onToggle}
    >
      {isOpen ? m.insights_less() : m.insights_more()}
    </Button>
  );
}

export type { MoreRowsProps };
export { MoreRows };
