const WHOLE_NUMBER = /^\d{1,3}$/u;

/** The whole number typed, or undefined when it is not one from `min` to `max`. */
function within(text: string, min: number, max: number): number | undefined {
  const trimmed = text.trim();
  const value = WHOLE_NUMBER.test(trimmed) ? Number(trimmed) : Number.NaN;
  return value >= min && value <= max ? value : undefined;
}

export { within };
