const MAX_INITIALS = 2;
const LETTER = /[\p{L}\p{N}]/u;

/** The first letters of a studio's first two words: "Estúdio Tinta Demo" is "ET". Empty for a name with no letters. */
function initials(name: string): string {
  return name
    .split(/\s+/u)
    .map((word) => LETTER.exec(word)?.[0] ?? "")
    .filter((letter) => letter !== "")
    .slice(0, MAX_INITIALS)
    .join("")
    .toUpperCase();
}

export { initials };
