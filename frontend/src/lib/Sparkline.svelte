<script lang="ts">
  /** A small line that shows how a number has changed. Without a value there is a gap. */
  let {
    values,
    label,
    width = 56,
    height = 30,
    bad = false,
    most = 0,
  }: {
    values: (number | null)[];
    /** What the line is about. */
    label: string;
    width?: number;
    height?: number;
    bad?: boolean;
    /** The value at the top. Otherwise, that is the highest one. */
    most?: number;
  } = $props();

  const margin = 2;
  const top = $derived(Math.max(1e-9, most, ...values.map((v) => v ?? 0)));
  const x = (i: number) => margin + (i * (width - 2 * margin)) / Math.max(1, values.length - 1);
  const y = (value: number) => height - margin - (value / top) * (height - 2 * margin);
  const line = $derived(
    values
      .map((v, i) => {
        if (v === null) return "";
        // A value on its own is a dot.
        return `${i === 0 || values[i - 1] === null ? "M" : "L"}${x(i).toFixed(1)} ${y(v).toFixed(1)}${(values[i - 1] ?? null) === null && (values[i + 1] ?? null) === null ? "h.01" : ""}`;
      })
      .join(""),
  );
</script>

<svg class={{ bad }} role="img" aria-label={label} {width} {height} viewBox="0 0 {width} {height}"><title>{label}</title><path d={line} /></svg>

<style>
  svg {
    flex: none;
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .bad {
    stroke: var(--bad);
  }
</style>
