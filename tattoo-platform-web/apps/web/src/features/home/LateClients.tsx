import type { ComponentProps, ReactElement } from "react";

import type { ClientList } from "@/features/clients/ClientList.tsx";
import type { ClientsPage } from "@/features/clients/ClientsPage.tsx";
import { LatePart } from "@/features/visitor/LatePart.tsx";
import { m } from "@/paraglide/messages.js";

const NO_PROPS = {};

async function loadList(): Promise<typeof ClientList> {
  const module = await import("@/features/clients/ClientList.tsx");
  return module.ClientList;
}

async function loadPage(): Promise<typeof ClientsPage> {
  const module = await import("@/features/clients/ClientsPage.tsx");
  return module.ClientsPage;
}

/** The client list as a part of the home, in its own chunk: a guest's home has it, and the staff's does not. */
function LateClientList(props: ComponentProps<typeof ClientList>): ReactElement {
  return <LatePart load={loadList} props={props} missing={m.clients_failed()} />;
}

/** The client list as the whole home, likewise: only while the server takes no uploads. */
function LateClientsPage(): ReactElement {
  return <LatePart load={loadPage} props={NO_PROPS} missing={m.clients_failed()} />;
}

export { LateClientList, LateClientsPage };
