// Takes the screenshots for README.md. It shows the built page in Chrome without a window and answers its calls
// with the made-up data of data.mjs, so neither the app nor AWS is needed. Build the app first, then run
//   node frontend/screenshots/shoot.mjs [name …]
// CHROME may name another browser that is based on Chromium.
import { spawn } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { extname, join } from "node:path";
import { answer } from "./data.mjs";
import { scenes } from "./scenes.mjs";

const root = join(import.meta.dirname, "..");
const bindings = join(root, "bindings/github.com/aluedtke7/cloudCommander");
const target = join(root, "../screenshots");
const origin = "https://cloudcommander.test";
/** The longest edge of an image in pixels. */
const longest = 1024;
const browser = process.env.CHROME ?? { darwin: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", win32: "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe" }[process.platform] ?? "google-chrome";

/** The bindings call methods by numbers. This finds their names. */
function methodNames() {
  const files = readdirSync(bindings, { recursive: true }).filter((file) => /(^|[\\/])(service|windows)\.ts$/.test(file));
  return new Map(
    files.flatMap((file) => {
      const service = file === "windows.ts" ? "windows" : file.split(/[\\/]/).at(-2);
      const calls = readFileSync(join(bindings, file), "utf8").matchAll(/export function (\w+)\([\s\S]*?\$Call\.ByID\((\d+)/g);
      return [...calls].map(([, method, id]) => [Number(id), `${service}.${method}`]);
    }),
  );
}

/** Starts the browser and returns a function that sends it commands. */
function start(profile, onevent) {
  const chrome = spawn(browser, ["--headless=new", "--remote-debugging-pipe", `--user-data-dir=${profile}`, "--no-first-run", "--disable-background-networking", "--hide-scrollbars", "--lang=en-GB", "about:blank"], { stdio: ["ignore", "ignore", "ignore", "pipe", "pipe"] });
  const waiting = new Map();
  let last = 0, text = "", ended = false;
  chrome.on("error", (error) => { throw error; });
  chrome.on("exit", () => {
    ended = true;
    waiting.forEach(({ reject }) => reject(new Error("The browser has ended")));
  });
  chrome.stdio[3].on("error", () => {}); // the end of the browser says it
  chrome.stdio[4].setEncoding("utf8").on("data", (data) => {
    const parts = (text + data).split("\0");
    text = parts.pop();
    for (const message of parts.map((part) => JSON.parse(part))) {
      const { resolve, reject } = waiting.get(message.id) ?? {};
      waiting.delete(message.id);
      if (message.error) reject?.(new Error(message.error.message));
      else if (resolve) resolve(message.result);
      else onevent(message);
    }
  });
  const send = (method, params = {}, sessionId) =>
    new Promise((resolve, reject) => {
      if (ended) return reject(new Error("The browser has ended"));
      waiting.set(++last, { resolve, reject });
      chrome.stdio[3].write(JSON.stringify({ id: last, method, params, sessionId }) + "\0");
    });
  return { chrome, send };
}

const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png", ".json": "application/json" };
const names = methodNames();

/** Answers a request of the page: a file, or a call that Go would carry out. */
function respond(scene, { url, postData }) {
  const { pathname } = new URL(url);
  if (pathname !== "/wails/runtime") {
    const file = pathname === "/" ? "/index.html" : pathname;
    try {
      return { type: types[extname(file)] ?? "application/octet-stream", body: readFileSync(join(root, "dist", file)) };
    } catch {
      return { code: 404, type: "text/plain", body: Buffer.from("") };
    }
  }
  const { object, args } = JSON.parse(postData);
  let value = null;
  if (object === 0 && args?.methodID) {
    const name = names.get(args.methodID);
    const answered = answer(scene, name, args.args ?? []);
    if (answered.unknown) console.warn(`${scene.name}: no data for ${name}`);
    value = answered.value;
  }
  return { type: "application/json", body: Buffer.from(JSON.stringify(value)) };
}

/** Runs before the page: tells it the system, and draws what the real window has around the page. */
const prepare = ({ style = "macos", theme = "light", dialog }) => `
  window._wails = { ...window._wails, environment: { OS: ${JSON.stringify(style === "macos" ? "darwin" : "windows")}, Arch: "arm64", Debug: false } };
  addEventListener("DOMContentLoaded", () => {
    if (${style !== "macos"}) return;
    document.documentElement.style.background = ${JSON.stringify(theme === "dark" ? "linear-gradient(160deg, #2b3447, #23262d)" : "linear-gradient(160deg, #dfe8f7, #eef1f6)")};
    const buttons = document.createElement("div");
    buttons.style.cssText = "position:fixed;z-index:99;left:20px;top:${dialog ? 14 : 20}px;display:flex;gap:9px";
    for (const color of ["#ff5f57", "#febc2e", "#28c840"]) buttons.insertAdjacentHTML("beforeend", '<i style="width:12px;height:12px;border-radius:50%;background:' + color + '"></i>');
    document.body.append(buttons);
  });
  window.wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
  /** Finds what the user would click on by a selector and its text. */
  window.find = (selector, text = "") => {
    const found = [...document.querySelectorAll(selector)].find((e) => (e.textContent + (e.getAttribute("aria-label") ?? "")).includes(text) && e.checkVisibility({ visibilityProperty: true }));
    if (!found) throw new Error("Nothing on the page is " + selector + " with " + text);
    return found;
  };
`;

async function main() {
  const wanted = process.argv.slice(2);
  const missing = wanted.filter((name) => !scenes.some((scene) => scene.name === name));
  if (missing.length) throw new Error(`There is no ${missing.join(", ")}. Known are ${scenes.map((scene) => scene.name).join(", ")}`);
  if (!existsSync(join(root, "dist/index.html"))) throw new Error("There is no page yet. Build the app first");
  mkdirSync(target, { recursive: true });
  const profile = mkdtempSync(join(tmpdir(), "screenshots-"));
  /** The scenes that are being shown, by the session of their page. */
  const shown = new Map();
  const { chrome, send } = start(profile, ({ method, params, sessionId: session }) => {
    const scene = shown.get(session);
    if (method === "Fetch.requestPaused") {
      const { code = 200, type, body } = respond(scene, params.request);
      send("Fetch.fulfillRequest", { requestId: params.requestId, responseCode: code, responseHeaders: [{ name: "Content-Type", value: type }], body: body.toString("base64") }, session).catch(() => {});
    } else if (method === "Runtime.exceptionThrown") {
      console.warn(`${scene?.name}: ${params.exceptionDetails.exception?.description ?? params.exceptionDetails.text}`);
      process.exitCode = 1;
    }
  });
  async function shoot(scene) {
    const { width = 1240, height = 775, hash = "main-1", theme = "light", act } = scene;
    const { targetId } = await send("Target.createTarget", { url: "about:blank" });
    const { sessionId } = await send("Target.attachToTarget", { targetId, flatten: true });
    shown.set(sessionId, scene);
    const page = (method, params) => send(method, params, sessionId);
    await page("Runtime.enable");
    await page("Page.enable");
    await page("Fetch.enable", { patterns: [{ urlPattern: "*" }] });
    await page("Emulation.setFocusEmulationEnabled", { enabled: true }); // or the page would count as hidden
    await page("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: longest / Math.max(width, height), mobile: false });
    await page("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: theme }, { name: "prefers-reduced-motion", value: "reduce" }] });
    await page("Page.addScriptToEvaluateOnNewDocument", { source: prepare(scene) });
    await page("Page.navigate", { url: `${origin}/#${hash}` });
    await new Promise((resolve) => setTimeout(resolve, 2000));
    if (act) {
      const { exceptionDetails } = await page("Runtime.evaluate", { expression: `(async () => { ${act} })()`, awaitPromise: true });
      if (exceptionDetails) throw new Error(`${scene.name}: ${exceptionDetails.exception?.description ?? exceptionDetails.text}`);
      await new Promise((resolve) => setTimeout(resolve, 900));
    }
    const { data } = await page("Page.captureScreenshot", { format: "png" });
    writeFileSync(join(target, `${scene.name}.png`), Buffer.from(data, "base64"));
    await send("Target.closeTarget", { targetId });
    console.log(scene.name);
  }
  try {
    const waiting = scenes.filter(({ name }) => !wanted.length || wanted.includes(name));
    // A few at a time, so that every page is ready in time.
    await Promise.all(Array.from({ length: 4 }, async () => {
      for (let scene; (scene = waiting.shift()); ) await shoot(scene);
    }));
  } finally {
    await send("Browser.close").catch(() => {});
    if (chrome.exitCode === null) await new Promise((resolve) => chrome.once("exit", resolve));
    rmSync(profile, { recursive: true, force: true, maxRetries: 5 });
  }
}

await main();
