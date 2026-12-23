import { m } from "@/paraglide/messages.js";

import type { SendDeps, SendOutcome, sendIntake as send } from "./sendIntake.ts";

/**
 * The chunk that sends the request, asked for when the form opens and again by "Enviar". Undefined when it does not
 * arrive: after a deploy the server no longer has the chunks of the page that is open. Nothing here remembers that.
 */
async function loadSendIntake(): Promise<typeof send | undefined> {
  try {
    const module = await import("./sendIntake.ts");
    return module.sendIntake;
  } catch {
    return undefined;
  }
}

/** `sendIntake`, once the code for it is here; without it nothing is sent, and the visitor is told to reload. */
async function sendIntake(answers: SendDeps["draft"]["draft"], deps: SendDeps): Promise<SendOutcome> {
  const loaded = await loadSendIntake();
  return loaded === undefined
    ? { kind: "refused", refusal: { screen: "summary", errors: {}, note: m.intake_error_reload() } }
    : loaded(answers, deps);
}

export { loadSendIntake, sendIntake };
