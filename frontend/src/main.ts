import { mount } from "svelte";
import "./tokens.css";
import "./controls.css";
import App from "./App.svelte";
import { preferences } from "./lib/preferences.svelte";
import { narrowScrollbars } from "./lib/scrollbars";
import { stages } from "./lib/stages.svelte";

narrowScrollbars();
await Promise.all([preferences.load(), stages.load()]);
mount(App, { target: document.getElementById("app")! });
