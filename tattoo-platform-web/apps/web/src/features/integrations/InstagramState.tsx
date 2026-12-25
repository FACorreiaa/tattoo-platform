import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { ConnectInstagram } from "./ConnectInstagram.tsx";
import type { InstagramConnection } from "./instagramQueries.ts";
import { WarningNote } from "./WarningNote.tsx";

/** What the card says and offers, by how the connection stands. */
function InstagramState({
  studioSlug,
  connection: { status, username },
}: {
  studioSlug: string;
  connection: InstagramConnection;
}): ReactElement | undefined {
  if (status === "none") {
    return (
      <>
        <div className="flex flex-col gap-2 text-base text-muted-foreground">
          <p>{m.instagram_lead()}</p>
          <p>{m.instagram_lead_account()}</p>
        </div>
        <ConnectInstagram studioSlug={studioSlug}>{m.instagram_connect()}</ConnectInstagram>
      </>
    );
  }
  const account =
    username === undefined ? m.instagram_account_unknown() : m.instagram_account({ account: `@${username}` });
  if (status === "active") {
    return (
      <div className="flex flex-col gap-2 text-base">
        <p className="wrap-anywhere">{account}</p>
        <p className="text-muted-foreground">{m.instagram_how_to()}</p>
      </div>
    );
  }
  return (
    <>
      <div className="rounded-md bg-card p-4">
        <WarningNote>
          <p className="font-semibold">{m.instagram_broken()}</p>
          <p>{m.instagram_broken_body()}</p>
        </WarningNote>
      </div>
      <ConnectInstagram studioSlug={studioSlug}>{m.instagram_reconnect()}</ConnectInstagram>
    </>
  );
}

export { InstagramState };
