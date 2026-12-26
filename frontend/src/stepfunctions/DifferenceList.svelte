<script lang="ts">
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import type { Difference } from "./compare";

  /** Lists what is not the same in two values, to jump there. */
  let {
    differences,
    whole,
    onchoose,
  }: {
    differences: Difference[];
    /** Names the value itself, if it differs as a whole. */
    whole: string;
    onchoose: (difference: Difference) => void;
  } = $props();

  const maximum = 200;
  const count = $derived(differences.length);
</script>

<aside>
  <strong role="status">
    {count === 0 ? t("data.same") : count === 1 ? t("data.difference") : t("data.differences", { count: number(count) })}
  </strong>
  {#each differences.slice(0, maximum) as d (d.row)}
    <button type="button" onclick={() => onchoose(d)}>
      <strong>{d.path || whole}</strong>
      <!-- Cut separately, or a long old value would hide the new one. -->
      <code title={d.left}>{d.left ?? t("data.missing")}</code>
      <code title={d.right}>→ {d.right ?? t("data.missing")}</code>
    </button>
  {/each}
  {#if count > maximum}<p>{t("data.moreDifferences", { count: number(count - maximum) })}</p>{/if}
</aside>

<style>
  aside {
    width: 230px;
    flex: none;
    overflow: auto;
    border-left: 1px solid var(--line);
  }
  aside > strong {
    padding: 11px 12px;
    display: block;
    border-bottom: 1px solid var(--line);
  }
  button {
    width: 100%;
    padding: 8px 12px;
    display: flex;
    flex-direction: column;
    gap: 3px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    text-align: left;
    overflow-wrap: anywhere;
  }
  button:hover {
    background: var(--selected);
  }
  code {
    max-height: 4.4em;
    overflow: hidden;
    font-family: var(--mono);
    font-size: 11px;
  }
  p {
    padding: 14px;
    color: var(--muted);
    text-align: center;
  }
</style>
