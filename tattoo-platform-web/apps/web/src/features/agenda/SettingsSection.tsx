import type { ReactElement, ReactNode } from "react";

interface SettingsSectionProps {
  id: string;
  title: string;
  lead: string;
  children: ReactNode;
}

/** A part of the settings that is the studio's, not an artist's: its title, what it is for, and its form. */
function SettingsSection({ id, title, lead, children }: SettingsSectionProps): ReactElement {
  return (
    <section aria-labelledby={id} className="flex max-w-(--container-prose) flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h2 id={id} className="text-xl font-semibold">
          {title}
        </h2>
        <p className="text-base text-muted-foreground">{lead}</p>
      </div>
      {children}
    </section>
  );
}

export { SettingsSection };
