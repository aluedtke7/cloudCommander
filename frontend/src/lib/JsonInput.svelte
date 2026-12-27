<script lang="ts">
  import { isJson } from "../stepfunctions/json";
  import { t } from "./preferences.svelte";

  /** Lets the user write JSON, and says whether it is valid. */
  let {
    label,
    value = $bindable(),
    disabled = false,
    loading = false,
    text = false,
  }: { label: string; value: string; disabled?: boolean; loading?: boolean; /** Whether other text will do as well. */ text?: boolean } = $props();

  const id = $props.id();
  const valid = $derived(isJson(value));
  const wrong = $derived(!valid && !text);
</script>

<label for="{id}-input">{label}</label>
<textarea
  id="{id}-input"
  rows="9"
  spellcheck="false"
  autocapitalize="off"
  disabled={disabled || loading}
  aria-invalid={wrong}
  aria-describedby="{id}-problem"
  bind:value
></textarea>
<span id="{id}-problem" class={{ bad: wrong }} role="status">{t(loading ? "list.loading" : valid ? "json.valid" : wrong ? "json.invalid" : value ? "json.text" : "json.empty")}</span>

<style>
  label {
    margin-bottom: -6px;
  }
  textarea {
    min-height: 80px;
    max-height: 40vh;
    padding: 8px 10px;
    resize: vertical;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 8px);
    background: var(--field);
    color: var(--text);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }
  textarea[aria-invalid="true"] {
    border-color: var(--bad);
  }
  span {
    margin-top: -6px;
    color: var(--muted);
    font-size: 11px;
  }
  .bad {
    color: var(--bad);
  }
</style>
