// The cells of the screen's tables of a name and three counts. They fit a 360 px phone only without the space
// before the numbers, with small headings, and with a name that may break anywhere: a studio writes its own
// style names.

const NAME_CELL = "wrap-anywhere whitespace-normal";
const COUNT_CELL = "ps-0 text-end tabular-nums";
const COUNT_HEAD = "ps-0 text-end max-sm:text-xs";

export { COUNT_CELL, COUNT_HEAD, NAME_CELL };
