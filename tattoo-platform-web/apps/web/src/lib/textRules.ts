// The API's rules for the names and notes a visitor types, so that they meet them while typing.

/** A character with no shape of its own, such as a tab. */
const CONTROL = /\p{Cc}/u;
/** The longest name a visitor can give. */
const MAX_NAME = 80;

/** How many characters `text` has, as the API counts them: an emoji is one. */
function lengthOf(text: string): number {
  return text.match(/./gsu)?.length ?? 0;
}

/** One line of 1 to `max` characters, none of them invisible. */
function fits(text: string, max: number): boolean {
  const line = text.trim();
  return line !== "" && lengthOf(line) <= max && !CONTROL.test(line);
}

export { CONTROL, fits, lengthOf, MAX_NAME };
