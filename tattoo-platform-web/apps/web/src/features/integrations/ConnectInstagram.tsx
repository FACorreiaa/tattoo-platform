import { useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { failureMessage } from "@/features/clients/clientQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { instagramQuery, isOutdated, startInstagram } from "./instagramQueries.ts";
import { useLeaveTo } from "./useLeaveTo.ts";

/** The way to Instagram, to connect or to connect again. */
function ConnectInstagram({ studioSlug, children }: { studioSlug: string; children: string }): ReactElement {
  const queryClient = useQueryClient();
  const { queryKey } = instagramQuery(studioSlug);
  const { leave, isPending, error } = useLeaveTo({
    start: startInstagram,
    queryKey,
    onError: (failure) => {
      if (isOutdated(failure)) {
        void queryClient.invalidateQueries({ queryKey });
      }
    },
  });
  return (
    <div className="flex flex-col items-start gap-4">
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{failureMessage(error, () => m.instagram_connect_failed())}</ErrorNote>
      )}
      <Button variant="secondary" isPending={isPending} onPress={leave}>
        {children}
      </Button>
    </div>
  );
}

export { ConnectInstagram };
