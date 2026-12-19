import "@awesome.me/webawesome-pro/dist/components/bar-chart/bar-chart.js";
import type WaChart from "@awesome.me/webawesome-pro/dist/components/chart/chart.js";
import "@awesome.me/webawesome-pro/dist/components/line-chart/line-chart.js";
import { useMemo } from "react";

type ChartConfig = WaChart["config"];
type ChartPlugin = NonNullable<ChartConfig["plugins"]>[number];

export type ChartColor = "brand" | "success" | "warning";

const tokens: Record<ChartColor, string> = {
  brand: "var(--wa-color-brand-fill-loud)",
  success: "var(--wa-color-success-fill-loud)",
  warning: "var(--wa-color-warning-fill-loud)",
};

const swatches: Record<ChartColor, string> = {
  brand: "bg-brand",
  success: "bg-success",
  warning: "bg-warning",
};

export function ChartKey({ color, line = false }: { color: ChartColor; line?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`inline-block shrink-0 ${line ? "h-0.5 w-4" : "size-2.5"} ${swatches[color]}`}
    />
  );
}

const crosshair: ChartPlugin = {
  id: "crosshair",
  afterDatasetsDraw(chart) {
    const active = chart.getActiveElements()[0];
    if (!active) return;
    const { ctx, chartArea } = chart;
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(active.element.x, chartArea.top);
    ctx.lineTo(active.element.x, chartArea.bottom);
    ctx.lineWidth = 1;
    ctx.strokeStyle = getComputedStyle(chart.canvas)
      .getPropertyValue("--wa-color-neutral-border-loud")
      .trim();
    ctx.stroke();
    ctx.restore();
  },
};

export type ChartSeries = { label: string; color: ChartColor; values: number[] };

export function ChartTrend({
  label,
  description,
  labels,
  series,
}: {
  label: string;
  description: string;
  labels: string[];
  series: ChartSeries[];
}) {
  const config = useMemo<ChartConfig>(
    () => ({
      type: "line",
      data: {
        labels,
        datasets: series.map((line) => ({
          label: line.label,
          data: line.values,
          borderColor: tokens[line.color],
          backgroundColor: tokens[line.color],
          pointRadius: 0,
          pointHoverRadius: 4,
          pointHitRadius: 12,
        })),
      },
      options: {
        interaction: { mode: "index", intersect: false },
        plugins: { title: { display: false } },
        scales: {
          x: { ticks: { maxRotation: 0, autoSkipPadding: 16 } },
          y: { beginAtZero: true, ticks: { precision: 0 } },
        },
      },
      plugins: [crosshair],
    }),
    [labels, series],
  );
  return (
    <wa-line-chart
      className="h-64 w-full sm:h-72"
      label={label}
      description={description}
      grid="y"
      withoutLegend
      config={config}
    />
  );
}

export type ChartBar = { label: string; color: ChartColor; value: number };

export function ChartBars({
  label,
  description,
  bars,
}: {
  label: string;
  description: string;
  bars: ChartBar[];
}) {
  const config = useMemo<ChartConfig>(
    () => ({
      type: "bar",
      data: {
        labels: bars.map((bar) => bar.label),
        datasets: [
          {
            label,
            data: bars.map((bar) => bar.value),
            backgroundColor: bars.map((bar) => tokens[bar.color]),
            borderWidth: 0,
            borderRadius: 4,
            maxBarThickness: 24,
          },
        ],
      },
      options: {
        plugins: { title: { display: false } },
        scales: { x: { beginAtZero: true, ticks: { precision: 0 } } },
      },
    }),
    [label, bars],
  );
  return (
    <wa-bar-chart
      className="h-28 w-full"
      label={label}
      description={description}
      indexAxis="y"
      grid="x"
      withoutLegend
      config={config}
    />
  );
}
