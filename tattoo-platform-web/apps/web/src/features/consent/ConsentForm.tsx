import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import { clientsKey } from "@/features/clients/clientQueries.ts";
import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { RadioGroup } from "@/ui/RadioGroup.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { ConsentChannel, ConsentStatus } from "./consentQueries.ts";
import {
  CONSENT_STATUSES,
  CONSENT_WORDING_VERSION,
  consentFailureMessage,
  recordConsent,
  STATUS_LABELS,
  WORDING,
} from "./consentQueries.ts";

const MIN_PROOF = 3;
const MAX_PROOF = 500;

/** The API's refusals that one field owns; any other is said below the form. */
const FIELD_OF_CODE: Readonly<Record<string, "proof" | "status">> = {
  invalid_proof: "proof",
  invalid_consent_status: "status",
};

function proofProblem(proof: string): string | undefined {
  const { length } = proof.trim();
  return length < MIN_PROOF || length > MAX_PROOF ? m.consent_proof_invalid() : undefined;
}

interface ConsentFormProps {
  studioSlug: string;
  clientId: string;
  channel: ConsentChannel;
  /** Closes the dialog; called on cancel and once the record is saved. */
  close: () => void;
}

/** The dialog's form: the wording and its version, the status, the proof, and the save. */
function ConsentForm({ studioSlug, clientId, channel, close }: ConsentFormProps): ReactElement {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<ConsentStatus>("granted");
  const [proof, setProof] = useState("");
  const [checked, setChecked] = useState(false);
  const record = useMutation({
    mutationFn: () => recordConsent(clientId, { channel, status, proof: proof.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      close();
    },
  });
  const statuses = useMemo(() => CONSENT_STATUSES.map((value) => ({ value, label: STATUS_LABELS[value]() })), []);
  const { mutate, reset } = record;
  const onStatus = useCallback(
    (value: string) => {
      setStatus(CONSENT_STATUSES.find((option) => option === value) ?? "granted");
      reset();
    },
    [reset],
  );
  const onProof = useCallback(
    (value: string) => {
      setProof(value);
      reset();
    },
    [reset],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      setChecked(true);
      if (proofProblem(proof) === undefined) {
        mutate();
      }
    },
    [mutate, proof],
  );
  const field = FIELD_OF_CODE[codeOf(record.error) ?? ""];
  const proofError =
    (checked ? proofProblem(proof) : undefined) ?? (field === "proof" ? m.consent_proof_invalid() : undefined);
  const failure = record.isError && field === undefined && !isStudioSwitch(record.error);
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <p className="text-base">{WORDING[channel]()}</p>
        <p className="text-sm text-fg-muted">{m.consent_wording_version({ version: CONSENT_WORDING_VERSION })}</p>
      </div>
      <RadioGroup
        label={m.consent_status_label()}
        value={status}
        onChange={onStatus}
        options={statuses}
        error={field === "status" ? m.consent_invalid_status() : undefined}
      />
      <TextField
        label={m.consent_proof_label()}
        description={m.consent_proof_description()}
        autoComplete="off"
        value={proof}
        onChange={onProof}
        error={proofError}
      />
      {failure ? (
        <ErrorNote>{consentFailureMessage(record.error, () => m.consent_save_failed())}</ErrorNote>
      ) : undefined}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.consent_cancel()}
        </Button>
        <Button type="submit" variant="primary" isPending={record.isPending}>
          {m.consent_save()}
        </Button>
      </div>
    </form>
  );
}

export type { ConsentFormProps };
export { ConsentForm };
