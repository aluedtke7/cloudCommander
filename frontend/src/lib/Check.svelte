<script lang="ts">
  let {
    id,
    label,
    note,
    checked,
    onchange,
  }: { id: string; label: string; note: string; checked: boolean; onchange: (checked: boolean) => void } = $props();
</script>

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
</style>
