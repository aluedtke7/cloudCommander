<script lang="ts">
  import { System } from "@wailsio/runtime";
  import { Method } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Icon from "./lib/Icon.svelte";
  import { preferences, t } from "./lib/preferences.svelte";

  /** The ways to sign in, as a sidebar. */
  let { method, onchange }: { method: Method; onchange: (method: Method) => void } = $props();

  const mac = $derived(preferences.view.activeStyle === "macos");
  const methods = [
    [Method.MethodSSO, "person"],
    [Method.MethodProfile, "document"],
    [Method.MethodRole, "swap"],
    [Method.MethodKey, "key"],
  ] as const;
</script>

<div class={["sidebar", { mac, native: mac && System.IsMac() }]}>
  {#if System.IsMac()}<div class="titlebar"></div>{/if}
  <div role="radiogroup" aria-labelledby="methods">
    <h2 id="methods">{t("stage.login")}</h2>
    {#each methods as [m, icon] (m)}
      <label>
        <input
          type="radio"
          name="method"
          aria-describedby="method-{m}-note"
          checked={method === m}
          onchange={() => onchange(m)}
        />
        <Icon name={icon} size={17} />
        <span>
          {t(`method.${m}` as "method.sso")}
          <small id="method-{m}-note">{t(`method.${m}.note` as "method.sso.note")}</small>
        </span>
      </label>
    {/each}
  </div>
</div>

<style>
  .sidebar {
    width: 236px;
    flex: none;
    box-sizing: border-box;
    padding: 10px;
    border-right: 1px solid var(--line);
    background: var(--bg);
  }
  .sidebar.mac {
    padding-top: 0;
    background: var(--sidebar);
  }
  /* The frosted glass of the window shows here. */
  .sidebar.mac.native {
    background: var(--glass);
  }
  .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  h2 {
    padding: 0 10px 4px;
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  /* The whole row shows the selection, so the radio button itself is hidden. */
  label:has(input[type="radio"]) {
    position: relative;
    padding: 7px 10px;
    display: flex;
    align-items: center;
    gap: 10px;
    border-radius: var(--radius);
  }
  label:has(input[type="radio"]:checked) {
    background: var(--selected);
    font-weight: 600;
  }
  label:has(input[type="radio"]:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  input[type="radio"] {
    position: absolute;
    opacity: 0;
  }
  label :global(svg) {
    color: var(--accent);
  }
  small {
    display: block;
    font-size: 11px;
    font-weight: 400;
    color: var(--muted);
  }
</style>
