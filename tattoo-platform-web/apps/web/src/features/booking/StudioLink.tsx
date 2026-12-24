import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useEffect, useMemo, useState } from "react";

import { BackToStudio } from "@/features/studio/BackToStudio.tsx";
import { m } from "@/paraglide/messages.js";

import { getStudioName } from "./appointmentApi.ts";

function useStudioName(slug: string): string | undefined {
  const [name, setName] = useState<string>();
  useEffect(() => {
    let live = true;
    const load = async (): Promise<void> => {
      const next = await getStudioName(slug);
      if (live) {
        setName(next);
      }
    };
    void load();
    return () => {
      live = false;
    };
  }, [slug]);
  return name;
}

/** The way to the studio's page: by its name, once that is known. The session itself does not say whose it is. */
function StudioLink({ slug }: { slug: string }): ReactElement {
  const name = useStudioName(slug);
  const params = useMemo(() => ({ slug }), [slug]);
  const studio = useMemo(() => (name === undefined ? undefined : { slug, name }), [name, slug]);
  if (studio !== undefined) {
    return <BackToStudio studio={studio} />;
  }
  return (
    <Link
      to="/$slug"
      params={params}
      className="inline-flex min-h-11 items-center self-start text-base text-primary-text underline decoration-1 underline-offset-4"
    >
      {m.manage_studio()}
    </Link>
  );
}

export { StudioLink };
