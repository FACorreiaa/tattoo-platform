import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

/** "~14 cm", or "~14 × 8,5 cm" when the visitor gave a height too. The unit never wraps on its own. */
function sizeLabel(widthCm: number, heightCm?: number): string {
  const height = heightCm === undefined ? "" : ` × ${formatNumber(heightCm)}`;
  return `~${formatNumber(widthCm)}${height}\u00A0cm`;
}

/** When a request came in: "Recebido a 19 de dezembro de 2026 às 14:05". */
function receivedLabel(iso: string): string {
  const format = new Intl.DateTimeFormat(getLocale(), { dateStyle: "long", timeStyle: "short" });
  return m.inbox_received({ date: format.format(new Date(iso)) });
}

export { receivedLabel, sizeLabel };
