/**
 * The studio this tab itself just switched to, by slug. When `/me` then answers that studio, the change
 * is the one asked for here, not a switch made in another tab, so the console says nothing about it.
 */
let intended = undefined as string | undefined;

function intendSwitch(slug: string): void {
  intended = slug;
}

/** True when `slug` is the studio this tab asked for. Reads only, so a render may call it twice. */
function isIntendedSwitch(slug: string): boolean {
  return intended === slug;
}

function clearIntendedSwitch(): void {
  intended = undefined;
}

export { clearIntendedSwitch, intendSwitch, isIntendedSwitch };
