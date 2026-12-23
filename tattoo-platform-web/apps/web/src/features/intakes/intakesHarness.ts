import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";

import { GuestCard, GuestInbox, OwnerCard, OwnerInbox } from "./IntakesHarnessPages.tsx";

const CLIENT_PAGE = "client page";

function ClientPage(): string {
  return CLIENT_PAGE;
}

/** The inbox and a card, with somewhere for "Criar cliente" to go, opened at `path`. Stub fetch first. */
function openIntakes(path: string, role: "guest" | "owner" = "owner"): RenderedRoutes {
  const isOwner = role === "owner";
  return renderRoutes(
    {
      "/app/intakes": isOwner ? OwnerInbox : GuestInbox,
      "/app/intakes/$intakeId": isOwner ? OwnerCard : GuestCard,
      "/app/clients/$clientId": ClientPage,
    },
    path,
  );
}

export { CLIENT_PAGE, openIntakes };
