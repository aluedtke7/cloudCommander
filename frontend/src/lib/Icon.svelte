<script lang="ts" module>
  const paths = {
    box: "M8 1.8l5.6 3.1v6.2L8 14.2l-5.6-3.1V4.9zM2.4 4.9L8 8l5.6-3.1M8 8v6.2",
    gear: "M10.2 8a2.2 2.2 0 1 1-4.4 0 2.2 2.2 0 0 1 4.4 0zM8 1.8v2M8 12.2v2M1.8 8h2M12.2 8h2M3.6 3.6L5 5M11 11l1.4 1.4M12.4 3.6L11 5M5 11l-1.4 1.4",
    flow: "M6 2.2h4v3H6zM1.8 10.8h4v3h-4zM10.2 10.8h4v3h-4zM8 5.2V8M3.8 10.8V8h8.4v2.8",
    clock: "M14 8A6 6 0 1 1 2 8a6 6 0 0 1 12 0zM8 4.6V8l2.4 1.6",
    stop: "M14 8A6 6 0 1 1 2 8a6 6 0 0 1 12 0zM3.8 3.8l8.4 8.4",
    dashed: "M13.8 6.6a6 6 0 0 0-1.3-2.7M10.5 2.5a6 6 0 0 0-3-.5M4.8 2.9a6 6 0 0 0-2 2.1M2 7.6a6 6 0 0 0 .8 3.2M4.7 13a6 6 0 0 0 2.8 1M10.2 13.6a6 6 0 0 0 2.4-1.8M13.9 9.4l.1-1",
    down: "M4 6.2l4 4 4-4",
    up: "M4 9.8l4-4 4 4",
    warning: "M8 2.4l6.2 11H1.8zM8 6.6v3M8 11.4v.1",
    left: "M10 3.4L5.4 8l4.6 4.6",
    right: "M6 3.4L10.6 8 6 12.6",
    refresh: "M13.2 8a5.2 5.2 0 1 1-1.6-3.7M13.4 2.4v2.9h-2.9",
    ok: "M3 8.4l3.2 3.2L13 4.8",
    cross: "M4 4l8 8M12 4l-8 8",
    key: "M7.6 8a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 0 1 5.2 0zM7.6 8h6v2.2M11 8v1.8",
    cloud: "M4.5 12.8a3 3 0 0 1-.4-6 4 4 0 0 1 7.7.7 2.7 2.7 0 0 1-.3 5.3zM6.5 10.6l3-3M7.2 7.6h2.3v2.3",
    window: "M9.4 2.6h4v4M13.2 2.8L7.8 8.2M6.6 3.4H3.4a.8.8 0 0 0-.8.8v8.4c0 .4.4.8.8.8h8.4c.4 0 .8-.4.8-.8V9.4",
    person: "M8 7.6a2.7 2.7 0 1 0 0-5.4 2.7 2.7 0 0 0 0 5.4zM2.9 13.6c.4-2.5 2.5-3.9 5.1-3.9s4.7 1.4 5.1 3.9",
    document: "M4 1.8h5l3 3v9.4H4zM9 1.8v3h3",
    swap: "M2.6 5.2h10.2M10 2.4l2.8 2.8L10 8M13.4 10.8H3.2M6 8l-2.8 2.8L6 13.6",
    plus: "M8 3v10M3 8h10",
    search: "M11.4 7a4.4 4.4 0 1 1-8.8 0 4.4 4.4 0 0 1 8.8 0zM10.2 10.2l3.6 3.6",
    split: "M2.2 3.2h11.6v9.6H2.2zM8 3.2v9.6",
    splitDown: "M2.2 3.2h11.6v9.6H2.2zM2.2 8h11.6",
    sidebar: "M2.2 3.2h11.6v9.6H2.2zM6.2 3.2v9.6",
    lines: "M2.6 4h10.8M2.6 8h10.8M2.6 12h7",
    star: "M8 2l1.8 3.8 4.2.5-3.1 2.9.8 4.1L8 11.2l-3.7 2.1.8-4.1L2 6.3l4.2-.5z",
    lambda: "M4 2.6h1.5c.6 0 1 .3 1.2.9l3.2 9c.2.6.6.9 1.2.9H12M7.3 6.4L4 13.4",
    server: "M2.4 2.6h11.2v4.6H2.4zM2.4 8.8h11.2v4.6H2.4zM5 4.9h.1M5 11.1h.1",
    layers: "M8 2.2l6 3-6 3-6-3zM2 8.2l6 3 6-3M2 11.2l6 3 6-3",
    queue: "M1.8 4.4h12.4v7.2H1.8zM5.4 4.4v7.2M9 4.4v7.2",
    dashboard: "M2.2 2.4h5v6.4h-5zM9 2.4h4.8v3.4H9zM9 7.6h4.8v6H9zM2.2 10.6h5v3h-5z",
    parameter: "M2.4 4.6h6.2M12 4.6h1.6M2.4 11.4h1.8M7.6 11.4h6M12 4.6a1.7 1.7 0 1 1-3.4 0 1.7 1.7 0 0 1 3.4 0zM7.6 11.4a1.7 1.7 0 1 1-3.4 0 1.7 1.7 0 0 1 3.4 0z",
    topic: "M2.4 6.2v3.6h2.4l4.4 3V3.2l-4.4 3zM11.2 5.8a3 3 0 0 1 0 4.4M12.8 4a5.6 5.6 0 0 1 0 8",
    memory: "M4.4 4.4h7.2v7.2H4.4zM6.2 2v2.4M9.8 2v2.4M6.2 11.6V14M9.8 11.6V14M2 6.2h2.4M2 9.8h2.4M11.6 6.2H14M11.6 9.8H14",
    database: "M13 4c0 1.2-2.2 2.1-5 2.1S3 5.2 3 4s2.2-2.1 5-2.1S13 2.8 13 4zM3 4v8c0 1.2 2.2 2.1 5 2.1s5-.9 5-2.1V4M3 8c0 1.2 2.2 2.1 5 2.1S13 9.2 13 8",
    table: "M2.2 3h11.6v10H2.2zM2.2 6.3h11.6M6.2 6.3V13M2.2 9.6h11.6",
    api: "M4.8 4.6L1.6 8l3.2 3.4M11.2 4.6L14.4 8l-3.2 3.4M9.3 3.2L6.7 12.8",
    secret: "M7.6 11a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 0 1 5.2 0zM6.9 9.1L13 3M10.6 5.4l2 2",
    lock: "M3.6 7.2h8.8v6.2H3.6zM5.4 7.2V5.2a2.6 2.6 0 0 1 5.2 0v2",
    folder: "M2 3.8h4.2l1.4 1.8H14v6.8H2z",
    eye: "M1.6 8S4 3.8 8 3.8 14.4 8 14.4 8 12 12.2 8 12.2 1.6 8 1.6 8zM9.8 8a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0z",
    grip: "M6 3.5h.01M10 3.5h.01M6 8h.01M10 8h.01M6 12.5h.01M10 12.5h.01",
    bolt: "M9 1.8L3.6 9H8l-1 5.2L12.4 7H8z",
    frozen: "M8 1.8v12.4M2.6 4.9l10.8 6.2M13.4 4.9L2.6 11.1M6.2 2.8L8 4.6l1.8-1.8M6.2 13.2L8 11.4l1.8 1.8",
    download: "M8 2.2v7.6M4.8 6.8L8 10l3.2-3.2M2.6 13.4h10.8",
  };
  export type IconName = keyof typeof paths;
</script>

<script lang="ts">
  let { name, size = 15, filled = false }: { name: IconName; size?: number; filled?: boolean } = $props();
</script>

<svg class={{ filled }} aria-hidden="true" width={size} height={size} viewBox="0 0 16 16"><path d={paths[name]} /></svg>

<style>
  svg {
    flex: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .filled {
    fill: currentColor;
  }
</style>
