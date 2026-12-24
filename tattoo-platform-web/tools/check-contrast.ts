import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

// Run with `node tools/check-contrast.ts`. Exits 1 if any theme in packages/ui-tokens/themes breaks a
// contrast pair of the theme contract (DESIGN.md section 3) in light or dark mode. `--table` prints
// every ratio, for copying into DESIGN.md.
//
// A theme file holds a light block (a selector without `.dark`) and a dark block (with `.dark`). Dark
// inherits every variable it does not set, as the cascade does. Colours may be hex, `rgb()` or
// `oklch()`; a value that is a `var()` resolves through the same mode.

const THEMES_DIRECTORY = new URL("../packages/ui-tokens/themes/", import.meta.url);
const TEXT = 4.5;
const NON_TEXT = 3;

/** The four surfaces text and controls sit on. */
const SURFACES = ["background", "card", "muted", "popover"] as const;

interface Pair {
  fg: string;
  bg: string;
  min: number;
}

function onSurfaces(fg: string, min: number): Pair[] {
  return SURFACES.map((bg) => ({ fg, bg, min }));
}

const PAIRS: Pair[] = [
  ...onSurfaces("foreground", TEXT),
  ...onSurfaces("muted-foreground", TEXT),
  ...onSurfaces("subtle-foreground", TEXT),
  ...onSurfaces("primary-text", TEXT),
  ...onSurfaces("destructive", TEXT),
  ...onSurfaces("success", TEXT),
  ...onSurfaces("warning", TEXT),
  ...onSurfaces("input", NON_TEXT),
  ...onSurfaces("ring", NON_TEXT),
  // A field (input, select, checkbox) holds the value and its placeholder.
  { fg: "foreground", bg: "field", min: TEXT },
  { fg: "subtle-foreground", bg: "field", min: TEXT },
  { fg: "card-foreground", bg: "card", min: TEXT },
  { fg: "popover-foreground", bg: "popover", min: TEXT },
  { fg: "secondary-foreground", bg: "secondary", min: TEXT },
  { fg: "accent-foreground", bg: "accent", min: TEXT },
  { fg: "sidebar-foreground", bg: "sidebar", min: TEXT },
  { fg: "primary-foreground", bg: "primary", min: TEXT },
  { fg: "primary-foreground", bg: "primary-hover", min: TEXT },
  { fg: "primary-foreground", bg: "primary-pressed", min: TEXT },
  { fg: "destructive-foreground", bg: "destructive", min: TEXT },
  { fg: "tier-foreground", bg: "tier-bronze", min: TEXT },
  { fg: "tier-foreground", bg: "tier-silver", min: TEXT },
  { fg: "tier-foreground", bg: "tier-gold", min: TEXT },
  { fg: "tier-black-foreground", bg: "tier-black", min: TEXT },
  // The inverse band: its text, which is also its focus ring, and the one primary button on it.
  { fg: "inverse-foreground", bg: "inverse", min: TEXT },
  { fg: "primary", bg: "inverse", min: NON_TEXT },
];

/**
 * Extensions a theme may leave out (DESIGN.md, "Adding a theme"). Each falls back as base.css does, so a
 * raw tweakcn paste is checked with the values it will actually render.
 */
const FALLBACKS: Record<string, string> = {
  "primary-hover": "primary",
  "primary-pressed": "primary",
  "primary-text": "primary",
  "destructive-foreground": "primary-foreground",
  "subtle-foreground": "muted-foreground",
  field: "muted",
  success: "foreground",
  warning: "foreground",
  "tier-foreground": "primary-foreground",
  "tier-black-foreground": "foreground",
  "tier-bronze": "muted",
  "tier-silver": "muted",
  "tier-gold": "muted",
  "tier-black": "muted",
  inverse: "foreground",
  "inverse-foreground": "background",
};

type Rgb = [number, number, number];

/** The sRGB transfer function (IEC 61966-2-1) and WCAG's relative-luminance weights. */
const SRGB = {
  encodeKnee: 0.0031308,
  decodeKnee: 0.04045,
  slope: 12.92,
  scale: 1.055,
  offset: 0.055,
  gamma: 2.4,
  red: 0.2126,
  green: 0.7152,
  blue: 0.0722,
  flare: 0.05,
} as const;

/** OKLab to LMS and LMS to linear sRGB (Björn Ottosson's matrices). */
const OKLAB = {
  lA: 0.3963377774,
  lB: 0.2158037573,
  mA: -0.1055613458,
  mB: -0.0638541728,
  sA: -0.0894841775,
  sB: -1.291485548,
  rL: 4.0767416621,
  rM: -3.3077115913,
  rS: 0.2309699292,
  gL: -1.2684380046,
  gM: 2.6097574011,
  gS: -0.3413193965,
  bL: -0.0041960863,
  bM: -0.7034186147,
  bS: 1.707614701,
} as const;

const CHANNEL_MAX = 255;
const HEX_RADIX = 16;
const HALF_TURN_DEGREES = 180;
const PERCENT = 100;
const CUBE = 3;

function clamp01(value: number): number {
  return Math.min(1, Math.max(0, value));
}

/** sRGB channel (0–1, gamma-encoded) from linear light. */
function encode(linear: number): number {
  return linear <= SRGB.encodeKnee ? SRGB.slope * linear : SRGB.scale * linear ** (1 / SRGB.gamma) - SRGB.offset;
}

/** Linear light from a gamma-encoded sRGB channel. */
function decode(channel: number): number {
  return channel <= SRGB.decodeKnee ? channel / SRGB.slope : ((channel + SRGB.offset) / SRGB.scale) ** SRGB.gamma;
}

/** OKLCH to gamma-encoded sRGB, clipped to the gamut. */
function fromOklch(lightness: number, chroma: number, hueDegrees: number): Rgb {
  const hue = (hueDegrees * Math.PI) / HALF_TURN_DEGREES;
  const green2red = chroma * Math.cos(hue);
  const blue2yellow = chroma * Math.sin(hue);
  const long = (lightness + OKLAB.lA * green2red + OKLAB.lB * blue2yellow) ** CUBE;
  const medium = (lightness + OKLAB.mA * green2red + OKLAB.mB * blue2yellow) ** CUBE;
  const short = (lightness + OKLAB.sA * green2red + OKLAB.sB * blue2yellow) ** CUBE;
  return [
    encode(clamp01(OKLAB.rL * long + OKLAB.rM * medium + OKLAB.rS * short)),
    encode(clamp01(OKLAB.gL * long + OKLAB.gM * medium + OKLAB.gS * short)),
    encode(clamp01(OKLAB.bL * long + OKLAB.bM * medium + OKLAB.bS * short)),
  ];
}

const HEX_PATTERN = /^#(?<red>[\da-f]{2})(?<green>[\da-f]{2})(?<blue>[\da-f]{2})$/u;
const RGB_PATTERN = /^rgba?\(\s*(?<red>[\d.]+)[\s,]+(?<green>[\d.]+)[\s,]+(?<blue>[\d.]+)/u;
const OKLCH_PATTERN = /^oklch\(\s*(?<lightness>[\d.]+)(?<percent>%?)\s+(?<chroma>[\d.]+)\s+(?<hue>[\d.]+)/u;

function parseColour(value: string): Rgb | undefined {
  const text = value.trim().toLowerCase();
  const hex = HEX_PATTERN.exec(text)?.groups;
  if (hex !== undefined) {
    const channel = (digits: string | undefined): number => Number.parseInt(digits ?? "", HEX_RADIX) / CHANNEL_MAX;
    return [channel(hex["red"]), channel(hex["green"]), channel(hex["blue"])];
  }
  const rgb = RGB_PATTERN.exec(text)?.groups;
  if (rgb !== undefined) {
    return [Number(rgb["red"]) / CHANNEL_MAX, Number(rgb["green"]) / CHANNEL_MAX, Number(rgb["blue"]) / CHANNEL_MAX];
  }
  const oklch = OKLCH_PATTERN.exec(text)?.groups;
  if (oklch !== undefined) {
    const lightness = Number(oklch["lightness"]) / (oklch["percent"] === "%" ? PERCENT : 1);
    return fromOklch(lightness, Number(oklch["chroma"]), Number(oklch["hue"]));
  }
  return undefined;
}

function luminance([red, green, blue]: Rgb): number {
  return SRGB.red * decode(red) + SRGB.green * decode(green) + SRGB.blue * decode(blue);
}

function contrast(first: Rgb, second: Rgb): number {
  const [light = 0, dark = 0] = [luminance(first), luminance(second)].toSorted((left, right) => right - left);
  return (light + SRGB.flare) / (dark + SRGB.flare);
}

type Variables = Map<string, string>;

const RULE_PATTERN = /(?<selector>[^{}]+)\{(?<body>[^{}]*)\}/gu;
const DECLARATION_PATTERN = /--(?<name>[\w-]+)\s*:\s*(?<value>[^;]+);/gu;
const REFERENCE_PATTERN = /^var\(--(?<name>[\w-]+)\)$/u;
const COMMENT_PATTERN = /\/\*[\s\S]*?\*\//gu;

/** The custom properties of every rule whose selector passes `keep`, later rules winning. */
function collect(css: string, keep: (selector: string) => boolean): Variables {
  const variables: Variables = new Map();
  for (const rule of css.matchAll(RULE_PATTERN)) {
    const selector = (rule.groups?.["selector"] ?? "").trim();
    if (!selector.startsWith("@") && keep(selector)) {
      for (const declaration of (rule.groups?.["body"] ?? "").matchAll(DECLARATION_PATTERN)) {
        variables.set(declaration.groups?.["name"] ?? "", (declaration.groups?.["value"] ?? "").trim());
      }
    }
  }
  return variables;
}

function resolve(variables: Variables, name: string, seen = new Set<string>()): Rgb | undefined {
  if (seen.has(name)) {
    return undefined;
  }
  seen.add(name);
  const value = variables.get(name);
  if (value === undefined) {
    const fallback = FALLBACKS[name];
    return fallback === undefined ? undefined : resolve(variables, fallback, seen);
  }
  const reference = REFERENCE_PATTERN.exec(value)?.groups?.["name"];
  return reference === undefined ? parseColour(value) : resolve(variables, reference, seen);
}

/** Every pair of one theme in one mode: a problem per failure, and a table row per pair. */
function checkMode(label: string, variables: Variables, rows: string[]): string[] {
  const failures: string[] = [];
  for (const { fg, bg, min } of PAIRS) {
    const foreground = resolve(variables, fg);
    const background = resolve(variables, bg);
    if (foreground === undefined || background === undefined) {
      failures.push(`${label}: cannot resolve --${foreground === undefined ? fg : bg}`);
    } else {
      const ratio = contrast(foreground, background);
      rows.push(`${label}\t${fg} on ${bg}\t${ratio.toFixed(2)}\t(min ${min})`);
      if (ratio < min) {
        failures.push(`${label}: ${fg} on ${bg} is ${ratio.toFixed(2)}:1, needs ${min}:1`);
      }
    }
  }
  return failures;
}

// The default theme is also on `:root` and `:root.dark`, and `:root.dark` outranks a preset's light
// selector. So a preset sets, in each block, every variable the default sets there, or the default's
// value shows through.
const DEFAULT_THEME = "studio-ink.css";

/** The variables `blockVariables` lacks that the default theme sets in the same block, labelled `where`. */
function missing(where: string, blockVariables: Variables, defaultVariables: Variables): string[] {
  return [...defaultVariables.keys()]
    .filter((name) => !blockVariables.has(name))
    .map((name) => `${where}\t--${name} is not set, so the default theme's value shows through`);
}

const rows: string[] = [];
const problems: string[] = [];
const files = readdirSync(THEMES_DIRECTORY).filter((file) => file.endsWith(".css"));

function readTheme(file: string): string {
  return readFileSync(fileURLToPath(new URL(file, THEMES_DIRECTORY)), "utf8").replaceAll(COMMENT_PATTERN, "");
}

const defaultCss = files.includes(DEFAULT_THEME) ? readTheme(DEFAULT_THEME) : "";
const defaultLight = collect(defaultCss, (selector) => !selector.includes(".dark"));
const defaultDark = collect(defaultCss, (selector) => selector.includes(".dark"));

for (const file of files.toSorted()) {
  const css = readTheme(file);
  const ownLight = collect(css, (selector) => !selector.includes(".dark"));
  const ownDark = collect(css, (selector) => selector.includes(".dark"));
  const dark = new Map([...ownLight, ...ownDark]);
  problems.push(...checkMode(`${file}\tlight`, ownLight, rows), ...checkMode(`${file}\tdark`, dark, rows));
  if (file !== DEFAULT_THEME) {
    problems.push(
      ...missing(`${file}\tlight`, ownLight, defaultLight),
      ...missing(`${file}\tdark`, ownDark, defaultDark),
    );
  }
}
if (!files.includes(DEFAULT_THEME)) {
  problems.push(`${DEFAULT_THEME}, the default theme, is missing`);
}

if (process.argv.includes("--table")) {
  console.log(rows.join("\n"));
}
if (files.length === 0) {
  problems.push("no theme files found");
}
if (problems.length > 0) {
  console.error(`Contrast check failed:\n${problems.map((problem) => `  ${problem}`).join("\n")}`);
  process.exit(1);
}
console.log(`Contrast: ${files.length} theme(s), light and dark, every pair passes.`);
