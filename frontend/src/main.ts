import { mount } from "svelte";
import "./tokens.css";
import "./controls.css";
import App, { isDialog } from "./App.svelte";
import { favourites } from "./lib/favourites.svelte";
import { refuseDroppedLinks } from "./lib/foreignLinks";
import { preferences } from "./lib/preferences.svelte";
import { narrowScrollbars } from "./lib/scrollbars";
import { stages } from "./lib/stages.svelte";
import { workspace } from "./lib/workspace.svelte";

narrowScrollbars();
refuseDroppedLinks();
const start: Promise<void>[] = [preferences.load(), stages.load()];
if (!isDialog(location.hash)) start.push(workspace.load(location.hash.slice(1)), favourites.load());
await Promise.all(start);
mount(App, { target: document.getElementById("app")! });
