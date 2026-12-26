<script lang="ts">
  import { preferences } from "./preferences.svelte";
  import Row from "./Row.svelte";

  /** Turns a setting on or off: a switch in macOS style, otherwise a checkbox. */
  let {
    id,
    label,
    note,
    checked,
    onchange,
  }: { id: string; label: string; note: string; checked: boolean; onchange: (checked: boolean) => void } = $props();
</script>

{#if preferences.view.activeStyle === "macos"}
  <Row {label} {note} for={id} noteId="{id}-note">
    <input
      {id}
      type="checkbox"
      role="switch"
      aria-describedby="{id}-note"
      {checked}
      onchange={(e) => onchange(e.currentTarget.checked)}
    />
  </Row>
{:else}
  <div>
    <input
      {id}
      type="checkbox"
      aria-describedby="{id}-note"
      {checked}
      onchange={(e) => onchange(e.currentTarget.checked)}
    />
    <div class="text">
      <label for={id}>{label}</label>
      <p id="{id}-note">{note}</p>
    </div>
  </div>
{/if}

<style>
  div {
    display: flex;
    align-items: flex-start;
    gap: 9px;
  }
  .text {
    display: block;
  }
  input {
    margin: 3px 0 0;
    accent-color: var(--accent);
  }
  p {
    color: var(--muted);
  }
  /* The mini switch of macOS, which fits the height of a row. */
  [role="switch"] {
    position: relative;
    width: 28px;
    height: 16px;
    flex: none;
    margin: 0;
    appearance: none;
    border-radius: 8px;
    background: var(--switch-off);
    transition: background 0.15s;
  }
  [role="switch"]::before {
    content: "";
    position: absolute;
    top: 1.5px;
    left: 1.5px;
    width: 13px;
    height: 13px;
    border-radius: 50%;
    background: #ffffff;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.3);
    transition: transform 0.15s;
  }
  [role="switch"]:checked {
    background: var(--accent);
  }
  [role="switch"]:checked::before {
    transform: translateX(12px);
  }
  @media (prefers-reduced-motion: reduce) {
    [role="switch"],
    [role="switch"]::before {
      transition: none;
    }
  }
</style>
