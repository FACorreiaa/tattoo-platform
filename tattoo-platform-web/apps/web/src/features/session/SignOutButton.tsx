import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { useSignOut } from "./useSignOut.ts";

function SignOutButton({ className = "" }: { className?: string }): ReactElement {
  const { mutate, isPending, isError } = useSignOut();
  const signOut = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <>
      <Button variant="ghost" isPending={isPending} onPress={signOut} className={className}>
        {m.session_sign_out()}
      </Button>
      {isError ? <ErrorNote>{m.session_sign_out_failed()}</ErrorNote> : undefined}
    </>
  );
}

export { SignOutButton };
