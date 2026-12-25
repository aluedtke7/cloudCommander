<script lang="ts" module>
  const paths = {
    box: "M8 1.8l5.6 3.1v6.2L8 14.2l-5.6-3.1V4.9zM2.4 4.9L8 8l5.6-3.1M8 8v6.2",
    gear: "M10.2 8a2.2 2.2 0 1 1-4.4 0 2.2 2.2 0 0 1 4.4 0zM8 1.8v2M8 12.2v2M1.8 8h2M12.2 8h2M3.6 3.6L5 5M11 11l1.4 1.4M12.4 3.6L11 5M5 11l-1.4 1.4",
    refresh: "M13.2 8a5.2 5.2 0 1 1-1.6-3.7M13.4 2.4v2.9h-2.9",
    ok: "M3 8.4l3.2 3.2L13 4.8",
    cross: "M4 4l8 8M12 4l-8 8",
    key: "M7.6 8a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 0 1 5.2 0zM7.6 8h6v2.2M11 8v1.8",
    window: "M9.4 2.6h4v4M13.2 2.8L7.8 8.2M6.6 3.4H3.4a.8.8 0 0 0-.8.8v8.4c0 .4.4.8.8.8h8.4c.4 0 .8-.4.8-.8V9.4",
    person: "M8 7.6a2.7 2.7 0 1 0 0-5.4 2.7 2.7 0 0 0 0 5.4zM2.9 13.6c.4-2.5 2.5-3.9 5.1-3.9s4.7 1.4 5.1 3.9",
    document: "M4 1.8h5l3 3v9.4H4zM9 1.8v3h3",
    swap: "M2.6 5.2h10.2M10 2.4l2.8 2.8L10 8M13.4 10.8H3.2M6 8l-2.8 2.8L6 13.6",
    plus: "M8 3v10M3 8h10",
    download: "M8 2.2v7.6M4.8 6.8L8 10l3.2-3.2M2.6 13.4h10.8",
  };
  export type IconName = keyof typeof paths;
</script>

<script lang="ts">
  let { name, size = 15 }: { name: IconName; size?: number } = $props();
</script>

<svg aria-hidden="true" width={size} height={size} viewBox="0 0 16 16"><path d={paths[name]} /></svg>

<style>
  svg {
    flex: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
