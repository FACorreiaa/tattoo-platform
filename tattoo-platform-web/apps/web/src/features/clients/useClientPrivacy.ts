import type { QueryClient } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { m } from "@/paraglide/messages.js";

import { eraseClient, exportClient, failureMessage, isStudioSwitch } from "./clientQueries.ts";
import { rememberErasedClient } from "./erasedClient.ts";

/** How long the file's address stays after the download has begun: some browsers read it late. */
const KEEP_FILE_MS = 60_000;

/** Hands the browser a file to save under `name`. */
function saveFile(file: Blob, name: string): void {
  const address = URL.createObjectURL(file);
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  link.click();
  setTimeout(() => {
    URL.revokeObjectURL(address);
  }, KEEP_FILE_MS);
}

/** Drops what is cached of the client, and has every other screen read again: any of them may name them. */
function forgetClient(queryClient: QueryClient, clientId: string): void {
  queryClient.removeQueries({ type: "inactive", predicate: ({ queryKey }) => queryKey.includes(clientId) });
  void queryClient.invalidateQueries({ predicate: ({ queryKey }) => !queryKey.includes(clientId) });
}

/** A studio switched in another tab is said once, by the console's notice. */
function sayFailure(error: unknown, fallback: () => string): string | undefined {
  return error === null || isStudioSwitch(error) ? undefined : failureMessage(error, fallback);
}

interface ClientPrivacyActions {
  download: () => void;
  isDownloading: boolean;
  erase: () => void;
  isErasing: boolean;
  /** Why the last press came to nothing. */
  failure: string | undefined;
}

/** The export and the deletion of one client's data. Once deleted, the client list takes the page's place. */
function useClientPrivacy(clientId: string, name: string): ClientPrivacyActions {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const exporting = useMutation({
    mutationFn: () => exportClient(clientId),
    onSuccess: (file) => {
      saveFile(file, `${m.client_export_file({ name })}.zip`);
    },
  });
  const erasing = useMutation({
    mutationFn: () => eraseClient(clientId),
    onSuccess: () => {
      forgetClient(queryClient, clientId);
    },
  });
  useRecheckWhenLost(exporting.error ?? erasing.error);
  const { mutate: startExport, reset: resetExport } = exporting;
  const { mutate: startErase, reset: resetErase } = erasing;
  const download = useCallback(() => {
    resetErase();
    startExport();
  }, [resetErase, startExport]);
  const erase = useCallback(() => {
    resetExport();
    startErase(undefined, {
      // Told here and not in the mutation: this is not called once the user has left the page.
      onSuccess: ({ calendarEventsLeft }) => {
        const leave = async (): Promise<void> => {
          rememberErasedClient(calendarEventsLeft);
          // In the page's place, so that the browser's way back is not to a client who is gone.
          await navigate({ to: "/app/clients", replace: true });
          forgetClient(queryClient, clientId);
        };
        void leave();
      },
    });
  }, [clientId, navigate, queryClient, resetExport, startErase]);
  return {
    download,
    isDownloading: exporting.isPending,
    erase,
    isErasing: erasing.isPending,
    failure:
      sayFailure(exporting.error, () => m.client_export_failed()) ??
      sayFailure(erasing.error, () => m.client_erase_failed()),
  };
}

export type { ClientPrivacyActions };
export { useClientPrivacy };
