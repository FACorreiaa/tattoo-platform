import type { ReactElement } from "react";
import { useCallback } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { SignOutButton } from "./SignOutButton.tsx";
import { useChooseStudio } from "./useChooseStudio.ts";
import type { Me, Studio } from "./useMe.ts";

interface OptionProps {
  studio: Studio;
  /** The slug being opened, if any: that button spins and the others wait. */
  opening: string | undefined;
  onChoose: (slug: string) => void;
}

function StudioOption({ studio, opening, onChoose }: OptionProps): ReactElement {
  const choose = useCallback(() => {
    onChoose(studio.slug);
  }, [onChoose, studio.slug]);
  return (
    <li>
      <Button
        className="min-h-14 w-full justify-start text-left"
        isPending={opening === studio.slug}
        isDisabled={opening !== undefined && opening !== studio.slug}
        onPress={choose}
      >
        {studio.name}
      </Button>
    </li>
  );
}

/** Members of several studios with none active pick one; the console then opens on it. */
function StudioChooser({ me }: { me: Me }): ReactElement {
  const { mutate, isPending, isError, variables } = useChooseStudio();
  const choose = useCallback(
    (slug: string) => {
      mutate(slug);
    },
    [mutate],
  );
  return (
    <CenteredPage corner={LocaleSwitcher}>
      <div className="flex flex-col gap-4">
        <h1 className={PAGE_TITLE}>{m.chooser_title()}</h1>
        <p className="text-base text-muted-foreground">{m.chooser_lead()}</p>
      </div>
      {isError ? <ErrorNote>{m.chooser_failed()}</ErrorNote> : undefined}
      <ul className="flex flex-col gap-3">
        {me.memberships.map(({ tenant }) => (
          <StudioOption
            key={tenant.slug}
            studio={tenant}
            opening={isPending ? variables : undefined}
            onChoose={choose}
          />
        ))}
      </ul>
      <div className="flex flex-col items-start gap-3 border-t border-border pt-6">
        <p className="text-sm break-words text-subtle-foreground">{m.session_signed_in_as({ email: me.email })}</p>
        <SignOutButton />
      </div>
    </CenteredPage>
  );
}

export { StudioChooser };
