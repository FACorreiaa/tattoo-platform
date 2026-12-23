import type { PrivacyDialog } from "./PrivacyDialog.tsx";

/** The dialog's chunk: only a visitor who asks for the studio's privacy text needs it. */
function loadPrivacyDialog(): Promise<{ PrivacyDialog: typeof PrivacyDialog }> {
  return import("./PrivacyDialog.tsx");
}

export { loadPrivacyDialog };
