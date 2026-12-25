<script lang="ts">
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import Button from "./lib/Button.svelte";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
</script>

<div class="welcome">
  <span class="icon"><Icon name="box" size={26} /></span>
  <h1>{t("welcome.title")}</h1>
  <p>{t("welcome.text")}</p>
  <Button primary onclick={() => Windows.OpenAddStage()}><Icon name="plus" />{t("stage.add")}</Button>
</div>

<style>
  .welcome {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    text-align: center;
  }
  .icon {
    width: 52px;
    height: 52px;
    display: grid;
    place-items: center;
    border-radius: var(--radius-panel);
    background: var(--selected);
    color: var(--accent);
  }
  h1 {
    font-size: var(--title-size);
  }
  p {
    max-width: 380px;
    color: var(--muted);
  }
</style>
