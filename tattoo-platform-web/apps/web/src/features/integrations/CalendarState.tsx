import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { CalendarFacts, UnreadableCalendars } from "./CalendarFacts.tsx";
import { CalendarList } from "./CalendarList.tsx";
import type { CalendarConnection } from "./calendarQueries.ts";
import { useCalendarsQuery } from "./calendarQueries.ts";
import { ConnectButton } from "./ConnectButton.tsx";
import { useLookAgain } from "./useLookAgain.ts";
import { WarningNote } from "./WarningNote.tsx";

interface StateProps {
  studioSlug: string;
  connection: CalendarConnection;
}

interface CalendarStateProps extends StateProps {
  /** The artist has just come back from connecting it. */
  isNew: boolean;
}

function NotConnected({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <>
      <div className="flex flex-col gap-2 text-base text-muted-foreground">
        <p>{m.calendar_lead_sessions()}</p>
        <p>{m.calendar_lead_busy()}</p>
        <p>{m.calendar_lead_permission()}</p>
      </div>
      <ConnectButton studioSlug={studioSlug}>{m.calendar_connect()}</ConnectButton>
    </>
  );
}

/** Google ended the access: what stopped, what still counts, and the way back. */
function Broken({ studioSlug, connection: { accountLabel } }: StateProps): ReactElement {
  return (
    <>
      <div className="rounded-md bg-card p-4">
        <WarningNote>
          <p className="font-semibold">{m.calendar_broken()}</p>
          <p>{m.calendar_broken_body()}</p>
          {accountLabel === undefined ? undefined : (
            <p className="text-muted-foreground">{m.calendar_account_broken({ account: accountLabel })}</p>
          )}
        </WarningNote>
      </div>
      <ConnectButton studioSlug={studioSlug}>{m.calendar_reconnect()}</ConnectButton>
    </>
  );
}

/** What does not work because a permission was not given, and the way to give it. */
function MissingPermissions({ studioSlug, connection: { canReadBusy, canWrite } }: StateProps): ReactElement {
  return (
    <>
      <WarningNote>
        {canWrite ? undefined : <p>{m.calendar_no_write()}</p>}
        {canReadBusy ? undefined : <p>{m.calendar_no_read()}</p>}
        <p className="text-muted-foreground">{m.calendar_permission_hint()}</p>
      </WarningNote>
      <ConnectButton studioSlug={studioSlug}>{m.calendar_reconnect()}</ConnectButton>
    </>
  );
}

function Connected({ studioSlug, connection, isNew }: CalendarStateProps): ReactElement {
  const { canReadBusy, canWrite } = connection;
  const list = useQuery({ ...useCalendarsQuery(studioSlug), enabled: canReadBusy });
  const lookAgain = useLookAgain({ studioSlug, connection, calendars: list.data, isNew });
  return (
    <>
      <CalendarFacts studioSlug={studioSlug} connection={connection} calendars={list.data} />
      {canReadBusy && canWrite ? undefined : <MissingPermissions studioSlug={studioSlug} connection={connection} />}
      {canReadBusy ? (
        <>
          <UnreadableCalendars connection={connection} calendars={list.data} />
          <CalendarList studioSlug={studioSlug} list={list} onStored={lookAgain} />
        </>
      ) : undefined}
    </>
  );
}

/** What the card says and offers, by how the connection stands. */
function CalendarState({ studioSlug, connection, isNew }: CalendarStateProps): ReactElement | undefined {
  if (connection.status === "none") {
    return <NotConnected studioSlug={studioSlug} />;
  }
  if (connection.status === "active") {
    return <Connected studioSlug={studioSlug} connection={connection} isNew={isNew} />;
  }
  return connection.status === "off" ? undefined : <Broken studioSlug={studioSlug} connection={connection} />;
}

export { CalendarState };
