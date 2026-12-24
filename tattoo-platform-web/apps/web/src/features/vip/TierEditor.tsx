import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import { clientsKey } from "@/features/clients/clientQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { TierBadge } from "./TierBadge.tsx";
import type { VipTier, VipTierInput } from "./vipQueries.ts";
import { MAX_TIERS, saveTiers, tiersQuery, vipFailureMessage, vipKey } from "./vipQueries.ts";

const MAX_NAME = 30;
const MAX_PERKS = 200;
const MAX_DISCOUNT = 50;
const WHOLE = /^\d{1,9}$/u;

/** A tier as typed: numbers stay text until saved, so a half-typed one is never lost. */
interface Row {
  key: string;
  name: string;
  minScore: string;
  discountPct: string;
  perks: string;
}

type RowErrors = Partial<Record<"name" | "minScore" | "discountPct" | "perks", string>>;

const NO_ERRORS: RowErrors = {};

function whole(text: string): number | undefined {
  const trimmed = text.trim();
  return WHOLE.test(trimmed) ? Number(trimmed) : undefined;
}

function toRow(tier: VipTier): Row {
  return {
    key: tier.id,
    name: tier.name,
    minScore: String(tier.minScore),
    discountPct: String(tier.discountPct),
    perks: tier.perks,
  };
}

/** The API's rules for one row, said at the field; `previous` is the row above's minimum, if valid. */
function rowErrors(row: Row, previous: number | undefined, first: boolean): RowErrors {
  const errors: RowErrors = {};
  const name = row.name.trim();
  if (name.length === 0 || name.length > MAX_NAME) {
    errors.name = m.tiers_name_invalid();
  }
  const min = whole(row.minScore);
  if (min === undefined || min === 0) {
    errors.minScore = m.tiers_min_invalid();
  } else if (!first && previous !== undefined && min <= previous) {
    errors.minScore = m.tiers_min_rising({ min: String(previous) });
  }
  const discount = whole(row.discountPct);
  if (discount === undefined || discount > MAX_DISCOUNT) {
    errors.discountPct = m.tiers_discount_invalid();
  }
  if (row.perks.trim().length > MAX_PERKS) {
    errors.perks = m.tiers_perks_invalid();
  }
  return errors;
}

function allErrors(rows: readonly Row[]): RowErrors[] {
  return rows.map((row, index) => rowErrors(row, whole(rows[index - 1]?.minScore ?? ""), index === 0));
}

function toInput(rows: readonly Row[]): VipTierInput[] {
  return rows.map((row, index) => ({
    rank: index + 1,
    name: row.name.trim(),
    minScore: whole(row.minScore) ?? 0,
    discountPct: whole(row.discountPct) ?? 0,
    perks: row.perks.trim(),
  }));
}

interface TierRowProps {
  row: Row;
  rank: number;
  errors: RowErrors;
  canRemove: boolean;
  onChange: (key: string, patch: Partial<Row>) => void;
  onRemove: (key: string) => void;
}

/** One tier as a fieldset named "Nível n", its badge as it will look, its four fields and "remove". */
function TierRow({ row, rank, errors, canRemove, onChange, onRemove }: TierRowProps): ReactElement {
  const { key } = row;
  const set = (field: keyof Omit<Row, "key">) => (value: string) => {
    onChange(key, { [field]: value });
  };
  const remove = useCallback(() => {
    onRemove(key);
  }, [key, onRemove]);
  const legend = m.tiers_row_legend({ rank: String(rank) });
  const name = row.name.trim();
  // The badge as it will look once saved; none while the name is blank.
  const preview = useMemo(() => (name === "" ? undefined : { rank, name }), [name, rank]);
  return (
    <fieldset className="flex flex-col gap-4 border-t border-border pt-6">
      <legend className="sr-only">{legend}</legend>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-wrap items-center gap-3">
          <span aria-hidden="true" className="text-base font-semibold text-foreground">
            {legend}
          </span>
          <TierBadge tier={preview} />
        </div>
        <Button variant="ghost" isDisabled={!canRemove} onPress={remove}>
          {m.tiers_remove({ rank: String(rank) })}
        </Button>
      </div>
      <div className="grid gap-6 sm:grid-cols-2">
        <TextField label={m.tiers_name_label()} value={row.name} onChange={set("name")} error={errors.name} />
        <TextField
          label={m.tiers_min_label()}
          inputMode="numeric"
          value={row.minScore}
          onChange={set("minScore")}
          error={errors.minScore}
        />
        <TextField
          label={m.tiers_discount_label()}
          inputMode="numeric"
          value={row.discountPct}
          onChange={set("discountPct")}
          error={errors.discountPct}
        />
        <TextField label={m.tiers_perks_label()} value={row.perks} onChange={set("perks")} error={errors.perks} />
      </div>
    </fieldset>
  );
}

function useSave(studioSlug: string): ReturnType<typeof useMutation<VipTier[], Error, VipTierInput[]>> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: saveTiers,
    onSuccess: async (saved) => {
      queryClient.setQueryData(tiersQuery(studioSlug).queryKey, saved);
      // Every client's tier is worked out again in the background; badges and counts follow.
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: vipKey(studioSlug) }),
        queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) }),
      ]);
    },
  });
}

function blankRow(): Row {
  return { key: crypto.randomUUID(), name: "", minScore: "", discountPct: "0", perks: "" };
}

/** The rows being edited, with add (up to four), remove (down to one) and change. */
function useRows(tiers: readonly VipTier[]): {
  rows: Row[];
  add: () => void;
  remove: (key: string) => void;
  change: (key: string, patch: Partial<Row>) => void;
} {
  // A studio with no tiers yet starts from one blank row: the API takes one to four.
  const [rows, setRows] = useState<Row[]>(() => (tiers.length === 0 ? [blankRow()] : tiers.map((tier) => toRow(tier))));
  const add = useCallback(() => {
    setRows((current) => (current.length < MAX_TIERS ? [...current, blankRow()] : current));
  }, []);
  const remove = useCallback((key: string) => {
    setRows((current) => (current.length > 1 ? current.filter((row) => row.key !== key) : current));
  }, []);
  const change = useCallback((key: string, patch: Partial<Row>) => {
    setRows((current) => current.map((row) => (row.key === key ? { ...row, ...patch } : row)));
  }, []);
  return { rows, add, remove, change };
}

function TierForm({ studioSlug, tiers }: { studioSlug: string; tiers: readonly VipTier[] }): ReactElement {
  const { rows, add, remove, change } = useRows(tiers);
  const [checked, setChecked] = useState(false);
  const { mutate, isPending, isSuccess, error, reset } = useSave(studioSlug);
  const errors = checked ? allErrors(rows) : rows.map(() => ({}));
  const edit = useCallback(
    (key: string, patch: Partial<Row>) => {
      change(key, patch);
      reset();
    },
    [change, reset],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      setChecked(true);
      reset();
      if (allErrors(rows).every((found) => Object.keys(found).length === 0)) {
        mutate(toInput(rows));
      }
    },
    [mutate, reset, rows],
  );
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-6">
      {rows.map((row, index) => (
        <TierRow
          key={row.key}
          row={row}
          rank={index + 1}
          errors={errors[index] ?? NO_ERRORS}
          canRemove={rows.length > 1}
          onChange={edit}
          onRemove={remove}
        />
      ))}
      <div className="flex flex-col items-start gap-2 border-t border-border pt-6">
        <Button variant="secondary" isDisabled={rows.length >= MAX_TIERS} onPress={add}>
          {m.tiers_add()}
        </Button>
        {rows.length >= MAX_TIERS ? <p className="text-sm text-muted-foreground">{m.tiers_max()}</p> : undefined}
      </div>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{vipFailureMessage(error, () => m.tiers_failed())}</ErrorNote>
      )}
      <div className="flex flex-wrap items-center gap-4">
        <Button type="submit" variant="primary" isPending={isPending}>
          {m.tiers_save()}
        </Button>
        {isSuccess ? <output className="text-sm text-muted-foreground">{m.tiers_saved()}</output> : undefined}
      </div>
    </form>
  );
}

/**
 * The owner's tier editor: a row per tier with name, minimum score, discount and perks; add up to four,
 * remove down to one; save replaces them all. A rule broken is said at its row before anything is sent.
 */
function TierEditor({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const tiers = useQuery(tiersQuery(studioSlug));
  if (tiers.isPending) {
    return (
      <div aria-busy="true">
        <output className="sr-only">{m.common_loading()}</output>
      </div>
    );
  }
  if (tiers.isError) {
    return isStudioSwitch(tiers.error) ? undefined : (
      <ErrorNote>{vipFailureMessage(tiers.error, () => m.tiers_load_failed())}</ErrorNote>
    );
  }
  return <TierForm studioSlug={studioSlug} tiers={tiers.data} />;
}

export { TierEditor };
