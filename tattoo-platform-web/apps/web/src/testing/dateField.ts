import { fireEvent, within } from "@testing-library/react";
import { vi } from "vite-plus/test";

/**
 * happy-dom loops when React Aria collapses the selection inside a date segment (`selectionchange`
 * fires again synchronously). With no selection, React Aria skips that step and segments still type.
 * Undo with `vi.restoreAllMocks()`.
 */
function quietSelection(): void {
  // oxlint-disable-next-line unicorn/no-null -- `getSelection` answers null when there is no selection
  vi.spyOn(globalThis, "getSelection").mockReturnValue(null);
}

/** Types an ISO date (`2027-01-12`) into a React Aria date field, segment by segment, as a keyboard would. */
function typeDate(group: HTMLElement, iso: string): void {
  const [year = "", month = "", day = ""] = iso.split("-");
  const parts: Readonly<Record<string, string>> = { year, month, day };
  for (const segment of within(group).getAllByRole("spinbutton")) {
    const text = parts[segment.dataset["type"] ?? ""] ?? "";
    for (const character of text) {
      fireEvent(
        segment,
        new InputEvent("beforeinput", { inputType: "insertText", data: character, bubbles: true, cancelable: true }),
      );
    }
  }
}

export { quietSelection, typeDate };
