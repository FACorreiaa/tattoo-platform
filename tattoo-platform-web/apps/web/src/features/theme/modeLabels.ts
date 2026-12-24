import { m } from "@/paraglide/messages.js";

import type { ColorMode } from "./colorMode.ts";

const MODE_LABELS: Readonly<Record<ColorMode, () => string>> = {
  light: () => m.mode_light(),
  dark: () => m.mode_dark(),
  system: () => m.mode_system(),
};

export { MODE_LABELS };
