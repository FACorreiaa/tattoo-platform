import * as React from "react";
import * as RechartsPrimitive from "recharts";
import type { TooltipValueType } from "recharts";

import { cn } from "@/lib/cn.ts";

// Ours: only the lazy `/app/insights` chunk may import this file. Recharts is about 100 KiB gzipped,
// and any other importer would put it on a first load (`tools/check-bundle.ts`; AGENTS.md, Web).
//
// Ours, throughout: the logic is upstream's (shadcn 4.24.1, Recharts 3), rewritten only as far as this
// repo's lint asks, since the vendored files carry no inline disables: `undefined` for `null`, explicit
// comparisons for truthiness, type guards for upstream's `as` casts, stable keys for index keys, a
// `<style>` child for `dangerouslySetInnerHTML`, and the tooltip split into smaller components.

// Format: { THEME_NAME: CSS_SELECTOR }
const THEMES = { light: "", dark: ".dark" } as const;
type ThemeName = keyof typeof THEMES;
const THEME_NAMES: readonly ThemeName[] = ["light", "dark"];

const INITIAL_DIMENSION = { width: 320, height: 200 } as const;
type TooltipNameType = number | string;

type ChartConfig = Record<
  string,
  {
    label?: React.ReactNode;
    icon?: React.ComponentType;
  } & ({ color?: string; theme?: never } | { color?: never; theme: Record<ThemeName, string> })
>;
type ChartConfigItem = ChartConfig[string];

type ChartContextProps = {
  config: ChartConfig;
};

const ChartContext = React.createContext<ChartContextProps | undefined>(undefined);

function useChart() {
  const context = React.use(ChartContext);

  if (context === undefined) {
    throw new Error("useChart must be used within a <ChartContainer />");
  }

  return context;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function stringAt(source: unknown, key: string): string | undefined {
  if (!isRecord(source)) {
    return undefined;
  }
  const value = source[key];
  return typeof value === "string" ? value : undefined;
}

// Helper to extract item config from a payload.
function getPayloadConfigFromPayload(config: ChartConfig, payload: unknown, key: string) {
  if (!isRecord(payload)) {
    return undefined;
  }

  const configLabelKey = stringAt(payload, key) ?? stringAt(payload["payload"], key) ?? key;

  return config[configLabelKey] ?? config[key];
}

/** The first candidate that is text or a number, as text; upstream's `${a ?? b ?? "value"}`. */
function keyText(...candidates: unknown[]): string {
  for (const candidate of candidates) {
    if (typeof candidate === "string") {
      return candidate;
    }
    if (typeof candidate === "number") {
      return String(candidate);
    }
  }
  return "value";
}

function themeRule(theme: ThemeName, id: string, colorConfig: [string, ChartConfigItem][]): string {
  const lines = colorConfig.flatMap(([key, itemConfig]) => {
    const color = itemConfig.theme?.[theme] ?? itemConfig.color;
    return color === undefined ? [] : [`  --color-${key}: ${color};`];
  });
  return `\n${THEMES[theme]} [data-chart=${id}] {\n${lines.join("\n")}\n}\n`;
}

// Ours: the rules are the `<style>` element's text child, not `dangerouslySetInnerHTML`. Give colours
// as contract variables (`var(--chart-1)`), which change with the mode by themselves; `theme` is kept
// for upstream's API only.
function ChartStyle({ id, config }: { id: string; config: ChartConfig }) {
  const colorConfig = Object.entries(config).filter(
    ([, itemConfig]) => (itemConfig.theme ?? itemConfig.color) !== undefined,
  );

  if (colorConfig.length === 0) {
    return undefined;
  }

  return <style>{THEME_NAMES.map((theme) => themeRule(theme, id, colorConfig)).join("\n")}</style>;
}

// Ours: the grid lines are `stroke-border` at full strength (upstream's `/50` is not a contract
// colour). The `[&_.recharts-…]` selectors are upstream's and the only way to reach Recharts' own
// SVG, which takes no class names; they are the one place arbitrary selectors are allowed.
function ChartContainer({
  id,
  className,
  children,
  config,
  initialDimension = INITIAL_DIMENSION,
  ...props
}: React.ComponentProps<"div"> & {
  config: ChartConfig;
  children: React.ComponentProps<typeof RechartsPrimitive.ResponsiveContainer>["children"];
  initialDimension?: {
    width: number;
    height: number;
  };
}) {
  const uniqueId = React.useId();
  const chartId = `chart-${id ?? uniqueId.replaceAll(":", "")}`;
  const context = React.useMemo(() => ({ config }), [config]);

  return (
    <ChartContext.Provider value={context}>
      <div
        data-slot="chart"
        data-chart={chartId}
        className={cn(
          "flex aspect-video justify-center text-xs [&_.recharts-cartesian-axis-tick_text]:fill-muted-foreground [&_.recharts-cartesian-grid_line[stroke='#ccc']]:stroke-border [&_.recharts-curve.recharts-tooltip-cursor]:stroke-border [&_.recharts-dot[stroke='#fff']]:stroke-transparent [&_.recharts-layer]:outline-hidden [&_.recharts-polar-grid_[stroke='#ccc']]:stroke-border [&_.recharts-radial-bar-background-sector]:fill-muted [&_.recharts-rectangle.recharts-tooltip-cursor]:fill-muted [&_.recharts-reference-line_[stroke='#ccc']]:stroke-border [&_.recharts-sector]:outline-hidden [&_.recharts-sector[stroke='#fff']]:stroke-transparent [&_.recharts-surface]:outline-hidden",
          className,
        )}
        {...props}
      >
        <ChartStyle id={chartId} config={config} />
        <RechartsPrimitive.ResponsiveContainer initialDimension={initialDimension}>
          {children}
        </RechartsPrimitive.ResponsiveContainer>
      </div>
    </ChartContext.Provider>
  );
}

const ChartTooltip = RechartsPrimitive.Tooltip;

type TooltipIndicator = "line" | "dot" | "dashed";
type TooltipContentProps = RechartsPrimitive.DefaultTooltipContentProps<TooltipValueType, TooltipNameType>;
type TooltipPayload = NonNullable<TooltipContentProps["payload"]>;
type TooltipItem = TooltipPayload[number];

function isBlank(node: React.ReactNode): boolean {
  return node === undefined || node === null || node === false || node === "";
}

/** Recharts types a missing value as `undefined`, but a `null` datum arrives as it is. */
function isNull(value: unknown): boolean {
  return value === null;
}

function valueText(value: TooltipValueType): string {
  if (typeof value === "number") {
    return value.toLocaleString();
  }
  return typeof value === "string" ? value : value.join(", ");
}

// Ours: the colour goes straight into the swatch's `style`, memoised, where upstream sets two CSS
// variables through a cast; `rounded-sm` and a 1 px dashed border replace its arbitrary values.
function TooltipSwatch({
  color,
  indicator,
  nested,
}: {
  color: string | undefined;
  indicator: TooltipIndicator;
  nested: boolean;
}) {
  const style = React.useMemo(
    () => (indicator === "dashed" ? { borderColor: color } : { backgroundColor: color, borderColor: color }),
    [color, indicator],
  );
  return (
    <div
      className={cn("shrink-0 rounded-sm", {
        "h-2.5 w-2.5": indicator === "dot",
        "w-1": indicator === "line",
        "w-0 border border-dashed bg-transparent": indicator === "dashed",
        "my-0.5": nested && indicator === "dashed",
      })}
      style={style}
    />
  );
}

function TooltipItemBody({
  item,
  itemConfig,
  indicator,
  hideIndicator,
  nestLabel,
  tooltipLabel,
  color,
}: {
  item: TooltipItem;
  itemConfig: ChartConfigItem | undefined;
  indicator: TooltipIndicator;
  hideIndicator: boolean;
  nestLabel: boolean;
  tooltipLabel: React.ReactNode;
  color: string | undefined;
}) {
  const Icon = itemConfig?.icon;
  const indicatorColor = color ?? stringAt(item.payload, "fill") ?? item.color;
  return (
    <>
      {Icon === undefined ? undefined : <Icon />}
      {Icon === undefined && !hideIndicator ? (
        <TooltipSwatch color={indicatorColor} indicator={indicator} nested={nestLabel} />
      ) : undefined}
      <div className={cn("flex flex-1 justify-between leading-none", nestLabel ? "items-end" : "items-center")}>
        <div className="grid gap-1.5">
          {nestLabel ? tooltipLabel : undefined}
          <span className="text-muted-foreground">{itemConfig?.label ?? item.name}</span>
        </div>
        {item.value === undefined || isNull(item.value) ? undefined : (
          <span className="font-medium text-popover-foreground tabular-nums">{valueText(item.value)}</span>
        )}
      </div>
    </>
  );
}

/** The tooltip's heading: the configured label of the hovered category, through `labelFormatter`. */
function tooltipLabelOf(
  config: ChartConfig,
  {
    payload,
    label,
    labelFormatter,
    labelClassName,
    labelKey,
  }: {
    payload: TooltipPayload;
    label: React.ReactNode;
    labelFormatter: TooltipContentProps["labelFormatter"];
    labelClassName: string | undefined;
    labelKey: string | undefined;
  },
): React.ReactNode {
  const [item] = payload;
  const key = keyText(labelKey, item?.dataKey, item?.name);
  const itemConfig = getPayloadConfigFromPayload(config, item, key);
  const value: React.ReactNode =
    labelKey === undefined && typeof label === "string" ? (config[label]?.label ?? label) : itemConfig?.label;

  if (labelFormatter !== undefined) {
    return <div className={cn("font-medium", labelClassName)}>{labelFormatter(value, payload)}</div>;
  }

  if (isBlank(value)) {
    return undefined;
  }

  return <div className={cn("font-medium", labelClassName)}>{value}</div>;
}

// Ours: the tooltip is a floating layer, so it is `popover` with a 1 px `input` border and
// `shadow-lg` (DESIGN.md §3), not upstream's `bg-background` with a half-transparent border; values
// are in the UI face, not `font-mono`. A custom `formatter` gets Recharts' own fifth argument, the
// whole payload, where upstream passes the row's untyped datum.
function ChartTooltipContent({
  active,
  payload,
  className,
  indicator = "dot",
  hideLabel = false,
  hideIndicator = false,
  label,
  labelFormatter,
  labelClassName,
  formatter,
  color,
  nameKey,
  labelKey,
}: React.ComponentProps<typeof RechartsPrimitive.Tooltip> &
  React.ComponentProps<"div"> & {
    hideLabel?: boolean;
    hideIndicator?: boolean;
    indicator?: TooltipIndicator;
    nameKey?: string;
    labelKey?: string;
  } & Omit<TooltipContentProps, "accessibilityLayer">) {
  const { config } = useChart();

  if (active !== true || payload === undefined || payload.length === 0) {
    return undefined;
  }

  const tooltipLabel = hideLabel
    ? undefined
    : tooltipLabelOf(config, { payload, label, labelFormatter, labelClassName, labelKey });
  const nestLabel = payload.length === 1 && indicator !== "dot";

  return (
    <div
      className={cn(
        "grid min-w-32 items-start gap-1.5 rounded-lg border border-input bg-popover px-2.5 py-1.5 text-xs text-popover-foreground shadow-lg",
        className,
      )}
    >
      {nestLabel ? undefined : tooltipLabel}
      <div className="grid gap-1.5">
        {payload
          .filter((item) => item.type !== "none")
          .map((item, index) => {
            const key = keyText(nameKey, item.name, item.dataKey);
            const itemConfig = getPayloadConfigFromPayload(config, item, key);

            return (
              <div
                key={keyText(item.dataKey, item.name)}
                className={cn(
                  "flex w-full flex-wrap items-stretch gap-2 [&>svg]:h-2.5 [&>svg]:w-2.5 [&>svg]:text-muted-foreground",
                  indicator === "dot" && "items-center",
                )}
              >
                {formatter !== undefined && item.value !== undefined && item.name !== undefined ? (
                  formatter(item.value, item.name, item, index, payload)
                ) : (
                  <TooltipItemBody
                    item={item}
                    itemConfig={itemConfig}
                    indicator={indicator}
                    hideIndicator={hideIndicator}
                    nestLabel={nestLabel}
                    tooltipLabel={tooltipLabel}
                    color={color}
                  />
                )}
              </div>
            );
          })}
      </div>
    </div>
  );
}

const ChartLegend = RechartsPrimitive.Legend;

function LegendSwatch({ color }: { color: string | undefined }) {
  const style = React.useMemo(() => ({ backgroundColor: color }), [color]);
  return <div className="h-2 w-2 shrink-0 rounded-sm" style={style} />;
}

// Ours: upstream reads Recharts' `verticalAlign` to pad above or below, and Recharts 3.11 deprecates
// it. The legend pads above (`pt-3`, a legend under the chart); one above the chart passes
// `className="pt-0 pb-3"`. It wraps on a phone.
function ChartLegendContent({
  className,
  hideIcon = false,
  payload,
  nameKey,
}: React.ComponentProps<"div"> & {
  hideIcon?: boolean;
  nameKey?: string;
} & Pick<RechartsPrimitive.DefaultLegendContentProps, "payload">) {
  const { config } = useChart();

  if (payload === undefined || payload.length === 0) {
    return undefined;
  }

  return (
    <div className={cn("flex flex-wrap items-center justify-center gap-4 pt-3", className)}>
      {payload
        .filter((item) => item.type !== "none")
        .map((item) => {
          const key = keyText(nameKey, item.dataKey);
          const itemConfig = getPayloadConfigFromPayload(config, item, key);
          const Icon = itemConfig?.icon;

          return (
            <div
              key={keyText(item.dataKey, item.value)}
              className="flex items-center gap-1.5 [&>svg]:h-3 [&>svg]:w-3 [&>svg]:text-muted-foreground"
            >
              {Icon !== undefined && !hideIcon ? <Icon /> : <LegendSwatch color={item.color} />}
              {itemConfig?.label}
            </div>
          );
        })}
    </div>
  );
}

export type { ChartConfig };
export { ChartContainer, ChartLegend, ChartLegendContent, ChartStyle, ChartTooltip, ChartTooltipContent };
