import type { ReactElement } from "react";

import { LatePart } from "@/features/visitor/LatePart.tsx";
import { m } from "@/paraglide/messages.js";

import type { CancelBooking, CancelBookingProps } from "./CancelBooking.tsx";

async function loadCancelBooking(): Promise<typeof CancelBooking> {
  const module = await import("./CancelBooking.tsx");
  return module.CancelBooking;
}

/**
 * The way to call the session off, in its own chunk: only for a session that can still be cancelled, and after how it
 * stands is on the screen.
 */
function CancelPart(props: CancelBookingProps): ReactElement {
  return <LatePart load={loadCancelBooking} props={props} missing={m.manage_cancel_missing()} />;
}

export { CancelPart };
