import type { ReactElement } from "react";

import { LatePart } from "@/features/visitor/LatePart.tsx";
import { m } from "@/paraglide/messages.js";

import type { SessionForm, SessionFormProps } from "./SessionForm.tsx";

async function loadSessionForm(): Promise<typeof SessionForm> {
  const module = await import("./SessionForm.tsx");
  return module.SessionForm;
}

/** The form before a session, in its own chunk: only for a session that takes one, after how it stands is on the screen. */
function FormPart(props: SessionFormProps): ReactElement {
  return <LatePart load={loadSessionForm} props={props} missing={m.form_missing()} />;
}

export { FormPart };
