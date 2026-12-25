import { mount } from "svelte";
import "./tokens.css";
import App from "./App.svelte";
import { preferences } from "./lib/preferences.svelte";

await preferences.load();
mount(App, { target: document.getElementById("app")! });
