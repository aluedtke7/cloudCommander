import { mount } from "svelte";
import "./tokens.css";
import App from "./App.svelte";
import { preferences } from "./lib/preferences.svelte";
import { stages } from "./lib/stages.svelte";

await Promise.all([preferences.load(), stages.load()]);
mount(App, { target: document.getElementById("app")! });
