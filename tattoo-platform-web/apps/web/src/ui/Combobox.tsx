import type { ReactElement, RefObject } from "react";
import { useCallback, useLayoutEffect, useRef, useState } from "react";

import { Command, CommandEmpty, CommandInputBare, CommandItem, CommandList } from "@/components/ui/command.tsx";
import { Popover, PopoverAnchor, PopoverContent } from "@/components/ui/popover.tsx";
import { cn } from "@/lib/cn.ts";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

interface ComboboxOption {
  id: string;
  name: string;
}

interface ComboboxProps<Option extends ComboboxOption> {
  /** Always visible above the field. */
  label: string;
  /** What is typed; the caller searches with it and passes the matches as `options`. */
  inputValue: string;
  onInputChange: (text: string) => void;
  /** Already filtered: the list shows them as given. */
  options: readonly Option[];
  onSelect: (option: Option) => void;
  /** Said in the list when nothing matches. */
  emptyText: string;
  error?: string | undefined;
  description?: string | undefined;
  className?: string | undefined;
}

interface Opening {
  isOpen: boolean;
  setIsOpen: (isOpen: boolean) => void;
  anchor: RefObject<HTMLDivElement | null>;
  type: (text: string) => void;
  pick: (id: string) => void;
  keepFocus: (event: Event) => void;
  outside: (event: { target: EventTarget | null; preventDefault: () => void }) => void;
}

/** The list opens as something is typed, closes on a pick, and a press on the field does not close it. */
function useOpening<Option extends ComboboxOption>({
  options,
  onInputChange,
  onSelect,
}: Pick<ComboboxProps<Option>, "options" | "onInputChange" | "onSelect">): Opening {
  const [isOpen, setIsOpen] = useState(false);
  // oxlint-disable-next-line unicorn/no-null -- React's ref contract: null until the element mounts
  const anchor = useRef<HTMLDivElement>(null);
  const type = useCallback(
    (text: string) => {
      onInputChange(text);
      setIsOpen(text.trim() !== "");
    },
    [onInputChange],
  );
  const pick = useCallback(
    (id: string) => {
      const chosen = options.find((option) => option.id === id);
      if (chosen !== undefined) {
        onSelect(chosen);
        setIsOpen(false);
      }
    },
    [onSelect, options],
  );
  const keepFocus = useCallback((event: Event) => {
    event.preventDefault();
  }, []);
  const outside = useCallback((event: { target: EventTarget | null; preventDefault: () => void }) => {
    if (event.target instanceof Node && anchor.current?.contains(event.target) === true) {
      event.preventDefault();
    }
  }, []);
  return { isOpen, setIsOpen, anchor, type, pick, keepFocus, outside };
}

/**
 * A text field with a list of matches under it, composed from shadcn's popover and command (cmdk): the
 * field keeps focus while the arrow keys move through the list, Enter picks, Escape closes. Filtering is
 * the caller's (a server search), so cmdk's own is off and each option is keyed by its id, never its name.
 * cmdk names the field from its own hidden label (`label`), so the visible one is hidden from screen readers.
 */
function Combobox<Option extends ComboboxOption>({
  label,
  inputValue,
  onInputChange,
  options,
  onSelect,
  emptyText,
  error,
  description,
  className,
}: ComboboxProps<Option>): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const { isOpen, setIsOpen, anchor, type, pick, keepFocus, outside } = useOpening({
    options,
    onInputChange,
    onSelect,
  });
  // oxlint-disable-next-line unicorn/no-null -- React's ref contract: null until the element mounts
  const input = useRef<HTMLInputElement>(null);
  // cmdk always renders `aria-expanded="true"` and React never rewrites an unchanged prop, so the real
  // state is set on the element itself.
  useLayoutEffect(() => {
    input.current?.setAttribute("aria-expanded", String(isOpen));
  }, [isOpen]);
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", className)}>
      <span aria-hidden="true" className="text-sm font-medium text-muted-foreground">
        {label}
      </span>
      <Command label={label} shouldFilter={false} loop className="overflow-visible bg-transparent">
        <Popover open={isOpen} onOpenChange={setIsOpen}>
          <PopoverAnchor asChild>
            <div ref={anchor}>
              <CommandInputBare
                ref={input}
                value={inputValue}
                onValueChange={type}
                aria-invalid={message === undefined ? undefined : true}
                aria-describedby={ids.describedBy}
              />
            </div>
          </PopoverAnchor>
          {/* Mounted while closed (and hidden), so the field's `aria-controls` always names a list. */}
          <PopoverContent
            forceMount
            hidden={!isOpen}
            aria-label={label}
            align="start"
            onOpenAutoFocus={keepFocus}
            onInteractOutside={outside}
            className="w-(--radix-popover-trigger-width) p-1"
          >
            <CommandList>
              <CommandEmpty>{emptyText}</CommandEmpty>
              {options.map((option) => (
                <CommandItem key={option.id} value={option.id} onSelect={pick}>
                  {option.name}
                </CommandItem>
              ))}
            </CommandList>
          </PopoverContent>
        </Popover>
      </Command>
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { ComboboxOption, ComboboxProps };
export { Combobox };
