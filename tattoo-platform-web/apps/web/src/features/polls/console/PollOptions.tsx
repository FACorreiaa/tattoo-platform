import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { stylesQuery } from "@/features/styles/stylesQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { DraftOption } from "./pollQueries.ts";
import { MAX_OPTIONS, MIN_OPTIONS } from "./pollQueries.ts";

interface StyleChoice {
  value: string;
  label: string;
}

interface OptionRowProps {
  option: DraftOption;
  number: number;
  error: string | undefined;
  styles: readonly StyleChoice[];
  /** The option's style is not in the loaded list, so it needs a choice of its own to be shown. */
  unlisted: boolean;
  canRemove: boolean;
  onChange: (key: number, change: Partial<DraftOption>) => void;
  onRemove: (key: number) => void;
}

/** One option: its text, the style it stands for (optional) and, while there are more than two, "Tirar". */
function OptionRow({
  option,
  number,
  error,
  styles,
  unlisted,
  canRemove,
  onChange,
  onRemove,
}: OptionRowProps): ReactElement {
  const label = useCallback(
    (value: string) => {
      onChange(option.key, { label: value });
    },
    [onChange, option.key],
  );
  const style = useCallback(
    (value: string) => {
      onChange(option.key, { styleId: value });
    },
    [onChange, option.key],
  );
  const remove = useCallback(() => {
    onRemove(option.key);
  }, [onRemove, option.key]);
  // Without it the select would show "Sem estilo" while the draft still sends the id.
  const choices = useMemo(
    () => (unlisted ? [...styles, { value: option.styleId, label: m.poll_editor_style_archived() }] : styles),
    [option.styleId, styles, unlisted],
  );
  return (
    <li className="flex flex-col gap-3 sm:flex-row sm:items-start">
      <TextField
        label={m.poll_editor_option_label({ number })}
        value={option.label}
        onChange={label}
        error={error}
        className="min-w-0 flex-1"
      />
      <Select
        label={m.poll_editor_style_label({ number })}
        value={option.styleId}
        onChange={style}
        options={choices}
        className="sm:w-56"
      />
      {canRemove ? (
        <Button aria-label={m.poll_editor_remove_option({ number })} onPress={remove} className="self-start sm:mt-7">
          {m.poll_editor_remove_short()}
        </Button>
      ) : undefined}
    </li>
  );
}

interface PollOptionsProps {
  studioSlug: string;
  options: readonly DraftOption[];
  /** Why an option cannot be sent, by its `key`. */
  labelErrors: Readonly<Record<number, string>> | undefined;
  /** The count's error, ours or the API's. */
  error: string | undefined;
  onChange: (key: number, change: Partial<DraftOption>) => void;
  onAdd: () => void;
  onRemove: (key: number) => void;
}

/**
 * The 2 to 6 options and "Adicionar opção". The styles to pick from are the studio's active ones, and
 * an archived one that any option has, marked as archived: it is then on offer to every option, and leaves
 * the list once no option has it. One of an archived group is not in the list, so only its own option shows it.
 */
function PollOptions({
  studioSlug,
  options,
  labelErrors,
  error,
  onChange,
  onAdd,
  onRemove,
}: PollOptionsProps): ReactElement {
  const styles = useQuery(stylesQuery(studioSlug));
  const choices = useMemo(() => {
    const chosen = new Set(options.map(({ styleId }) => styleId));
    const offered = (styles.data ?? [])
      .filter(({ archived, id }) => !archived || chosen.has(id))
      .map(({ id, name, archived }) => ({ value: id, label: archived ? m.post_tags_archived({ name }) : name }));
    return [{ value: "", label: m.poll_editor_style_none() }, ...offered];
  }, [options, styles.data]);
  // The list leaves out the values of an archived group. Before it has loaded, nothing is known to be missing.
  const listed = useMemo(() => styles.data && new Set(styles.data.map(({ id }) => id)), [styles.data]);
  return (
    <fieldset className="flex flex-col gap-4">
      <legend className="text-base font-semibold">{m.poll_editor_options_title()}</legend>
      <p className="text-sm text-muted-foreground">{m.poll_editor_options_hint()}</p>
      <ul className="flex flex-col gap-4">
        {options.map((option, index) => (
          <OptionRow
            key={option.key}
            option={option}
            number={index + 1}
            error={labelErrors?.[option.key]}
            styles={choices}
            unlisted={option.styleId !== "" && listed?.has(option.styleId) === false}
            canRemove={options.length > MIN_OPTIONS}
            onChange={onChange}
            onRemove={onRemove}
          />
        ))}
      </ul>
      {error === undefined ? undefined : <ErrorNote>{error}</ErrorNote>}
      <Button className="self-start" isDisabled={options.length >= MAX_OPTIONS} onPress={onAdd}>
        {m.poll_editor_add_option()}
      </Button>
    </fieldset>
  );
}

export { PollOptions };
