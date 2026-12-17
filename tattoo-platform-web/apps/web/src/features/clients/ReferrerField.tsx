// React Aria's ComboBox says "nothing selected" with `null`.
/* oxlint-disable unicorn/no-null */
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";
import type { Key } from "react-aria-components";
import { ComboBox, FieldError, Input, Label, ListBox, ListBoxItem, Popover, Text } from "react-aria-components";

import { useDebouncedValue } from "@/lib/useDebouncedValue.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorIcon } from "@/ui/ErrorNote.tsx";

import type { ClientRef } from "./clientQueries.ts";
import { clientsQuery } from "./clientQueries.ts";

const SEARCH_DELAY_MS = 250;
/** Enough to find someone by a few letters of their name, few enough to read on a phone. */
const MAX_OPTIONS = 8;

interface ReferrerFieldProps {
  studioSlug: string;
  value: ClientRef | undefined;
  onChange: (value: ClientRef | undefined) => void;
  /** The client being edited: nobody refers themselves. */
  excludeId?: string | undefined;
  error?: string | undefined;
}

function EmptyState(): ReactElement {
  return <p className="px-3 py-3 text-sm text-muted-foreground">{m.client_referrer_none()}</p>;
}

/** The clients matching what is typed, from the same query as the list; the current choice stays findable. */
interface OptionsQuery {
  studioSlug: string;
  text: string;
  value: ClientRef | undefined;
  excludeId: string | undefined;
}

function useOptions({ studioSlug, text, value, excludeId }: OptionsQuery): ClientRef[] {
  const search = useDebouncedValue(text.trim(), SEARCH_DELAY_MS);
  const clients = useQuery({
    ...clientsQuery(studioSlug, search),
    enabled: search !== "" && search !== value?.name,
    placeholderData: keepPreviousData,
  });
  return useMemo(() => {
    const found = (clients.data?.items ?? [])
      .filter((client) => client.id !== excludeId)
      .slice(0, MAX_OPTIONS)
      .map(({ id, name }) => ({ id, name }));
    return value === undefined || found.some(({ id }) => id === value.id) ? found : [value, ...found];
  }, [clients.data, excludeId, value]);
}

/**
 * "Referred by": a React Aria combobox over the clients the caller can see, searched on the server as
 * the name is typed (`GET /clients?q=`, debounced). Clearing the text clears the referrer.
 */
function ReferrerField({ studioSlug, value, onChange, excludeId, error }: ReferrerFieldProps): ReactElement {
  const [text, setText] = useState(value?.name ?? "");
  const options = useOptions({ studioSlug, text, value, excludeId });
  const type = useCallback(
    (next: string) => {
      setText(next);
      if (next.trim() === "") {
        onChange(undefined);
      }
    },
    [onChange],
  );
  const select = useCallback(
    (key: Key | null) => {
      const chosen = options.find(({ id }) => id === key);
      if (chosen !== undefined) {
        onChange(chosen);
        setText(chosen.name);
      }
    },
    [onChange, options],
  );
  const message = error === "" ? undefined : error;
  return (
    <ComboBox
      className="flex flex-col gap-2"
      items={options}
      inputValue={text}
      onInputChange={type}
      value={value?.id ?? null}
      onChange={select}
      menuTrigger="input"
      allowsEmptyCollection
      isInvalid={message !== undefined}
    >
      <Label className="text-sm font-medium text-muted-foreground">{m.client_referrer_label()}</Label>
      <Input
        autoComplete="off"
        className="min-h-11 w-full rounded-md border border-input bg-muted px-3 text-base text-foreground transition-colors duration-fast ease-out placeholder:text-subtle-foreground data-invalid:border-destructive"
      />
      <FieldError className="flex items-start gap-2 text-sm text-destructive">
        <ErrorIcon />
        <span>{message}</span>
      </FieldError>
      {message === undefined ? (
        <Text slot="description" className="text-sm text-muted-foreground">
          {m.client_referrer_description()}
        </Text>
      ) : undefined}
      <Popover
        offset={4}
        className="w-(--trigger-width) overflow-auto rounded-lg border border-input bg-popover shadow-lg"
      >
        <ListBox<ClientRef>
          className="flex flex-col py-1 outline-none data-focus-visible:outline-2 data-focus-visible:-outline-offset-2 data-focus-visible:outline-ring data-focus-visible:outline-solid"
          renderEmptyState={EmptyState}
        >
          {(client) => (
            <ListBoxItem
              id={client.id}
              textValue={client.name}
              className="flex min-h-11 cursor-default items-center px-3 text-base text-foreground outline-none data-focus-visible:outline-2 data-focus-visible:-outline-offset-2 data-focus-visible:outline-ring data-focus-visible:outline-solid data-focused:bg-muted data-selected:font-semibold data-selected:text-primary-text"
            >
              {client.name}
            </ListBoxItem>
          )}
        </ListBox>
      </Popover>
    </ComboBox>
  );
}

export { ReferrerField };
