import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";
import type { Zone } from "@/lib/intakeTerms.ts";
import { ZONE_LABELS, ZONES } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";

import { CheckboxGrid, RuleSet } from "./CheckboxSet.tsx";
import type { RulesDraft } from "./rulesForm.ts";
import type { StyleChoices } from "./styleChoices.ts";
import { choicesOf } from "./styleChoices.ts";

interface ChoiceProps {
  draft: RulesDraft;
  error: string | undefined;
  onChange: (change: Partial<RulesDraft>) => void;
}

interface GroupProps {
  group: StyleChoices;
  selected: readonly string[];
  onToggle: (id: string, isExcluded: boolean) => void;
  /** Whether the group's name says anything: not when it would be "Outros" alone. */
  isNamed: boolean;
}

/** The styles of one tag group under its name, as the visitor's form shows them. */
function StyleGroupBoxes({ group, selected, onToggle, isNamed }: GroupProps): ReactElement {
  const options = useMemo(() => group.values.map(({ id, name }) => ({ value: id, label: name })), [group.values]);
  const boxes = <CheckboxGrid options={options} selected={selected} onToggle={onToggle} />;
  return isNamed ? (
    <fieldset className="min-w-0">
      <legend className="text-sm wrap-anywhere text-muted-foreground">{group.name ?? m.rules_styles_other()}</legend>
      {boxes}
    </fieldset>
  ) : (
    boxes
  );
}

/** The styles the form does not offer, from the studio's active post tags. */
function ExcludedStyles({
  draft,
  error,
  onChange,
  catalogue,
}: ChoiceProps & { catalogue: StyleGroupList }): ReactElement {
  const { excludedStyleIds } = draft;
  const groups = useMemo(() => choicesOf(catalogue), [catalogue]);
  const toggle = useCallback(
    (id: string, isExcluded: boolean) => {
      const others = excludedStyleIds.filter((excluded) => excluded !== id);
      onChange({ excludedStyleIds: isExcluded ? [...others, id] : others });
    },
    [excludedStyleIds, onChange],
  );
  return (
    <RuleSet legend={m.rules_styles()} error={error}>
      {groups.length === 0 ? <p className="text-base text-muted-foreground">{m.rules_styles_none()}</p> : undefined}
      {groups.map((group) => (
        <StyleGroupBoxes
          key={group.id}
          group={group}
          selected={excludedStyleIds}
          onToggle={toggle}
          isNamed={group.name !== undefined || groups.length > 1}
        />
      ))}
    </RuleSet>
  );
}

/** The parts of the body the studio does not tattoo, in the words of the visitor's form. */
function ExcludedZones({ draft, error, onChange }: ChoiceProps): ReactElement {
  const { excludedZones } = draft;
  const options = useMemo(() => ZONES.map((zone) => ({ value: zone, label: ZONE_LABELS[zone]() })), []);
  const toggle = useCallback(
    (toggled: Zone, isExcluded: boolean) => {
      onChange({
        excludedZones: ZONES.filter((zone) => (zone === toggled ? isExcluded : excludedZones.includes(zone))),
      });
    },
    [excludedZones, onChange],
  );
  return (
    <RuleSet legend={m.rules_zones()} error={error}>
      <CheckboxGrid options={options} selected={excludedZones} onToggle={toggle} />
    </RuleSet>
  );
}

export { ExcludedStyles, ExcludedZones };
