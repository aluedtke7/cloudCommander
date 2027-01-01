// What the screenshots show: the tabs of the window, and what the user does there before the picture is taken.
import { routes as r } from "./data.mjs";

const view = (route) => ({ view: route });
const beside = (first, second, ratio = 0.5) => ({ direction: "right", ratio, first: "direction" in first ? first : view(first), second: "direction" in second ? second : view(second) });
/** A tab with a single view, or with a layout. The second view of a list shows its entry. */
const tab = (content, rest = {}) => ({ layout: "view" in content && "stageId" in content ? view(content) : content, active: 0, ...rest });
const linked = { active: 1, links: [[0, 1]] };
const others = [tab(r.functions("dev")), tab(r.queue("prod"))];
/** A window whose current tab is the first one. */
const window = (...tabs) => ({ tabs: [...tabs, ...others], current: 0, sidebar: true, folded: ["dev|dashboards", "dev|ecs", "dev|stepfunctions"] });
/** Leaves more room for two views next to each other. */
const wide = (...tabs) => ({ ...window(...tabs), sidebar: false });

export const scenes = [
  { name: "side-by-side", window: window(tab(beside(r.executions("dev"), r.executions("prod")), { name: "Orders DEV and PROD", frozen: true })) },
  { name: "executions", window: window(tab(r.executions("dev"))), act: `find("tr", "order-20418").click(); await wait(900)` },
  { name: "execution", window: window(tab(r.execution("dev", "Pack parcels"))) },
  { name: "execution-data", window: window(tab(r.data("dev", "Render documents"))) },
  { name: "ecs-service", window: wide(tab(beside(r.cluster("prod"), r.service("prod"), 0.42), linked)) },
  { name: "ecs-definitions", window: wide(tab(beside(r.taskDefinitions("prod"), r.taskDefinition("prod"), 0.48), linked)) },
  { name: "ecs-revisions", window: window(tab(r.revisions("prod"))) },
  { name: "lambda", window: wide(tab(beside(r.functions("prod"), r.function("prod"), 0.45), linked)) },
  { name: "ecr", window: wide(tab(beside(r.repositories("dev"), r.repository("dev"), 0.5), linked)), act: `[...document.querySelectorAll("tr")].findLast((row) => row.textContent.includes("2.29.0")).click()` },
  { name: "ec2", window: wide(tab(beside(r.instances("dev"), r.instance("dev"), 0.5), linked)) },
  { name: "sqs", window: wide(tab(beside(r.queues("prod"), r.queue("prod"), 0.45), linked)) },
  { name: "dynamodb", window: wide(tab(beside(r.tables("prod"), r.table("prod"), 0.45), linked)) },
  { name: "dynamodb-items", window: wide(tab(r.items("prod"))), act: `find("button", "Query").click(); await wait(500); document.querySelector("tbody tr").click(); await wait(200); find("td button", "address").click(); await wait(200); [...document.querySelectorAll("td")].at(-1).scrollIntoView({ block: "end" }); await wait(200)` },
  { name: "dynamodb-change", window: wide(tab(r.items("prod"))), act: `find("button", "Query").click(); await wait(500); document.querySelector("tbody tr").click(); await wait(200); find("button", "Change").click(); await wait(400); const field = document.querySelector("dialog textarea"); field.value = field.value.replace("FAILED", "OPEN").replace('"express": true', '"retryCount": 0'); field.dispatchEvent(new Event("input", { bubbles: true })); await wait(500)` },
  { name: "rds", window: wide(tab(beside(r.databases("prod"), r.database("prod"), 0.5), linked)) },
  { name: "rds-restart", window: wide(tab(r.database("prod"))), act: `find("button", "Restart").click(); await wait(300); document.querySelector("dialog [type=checkbox]").click(); await wait(300)` },
  { name: "elasticache", window: wide(tab(beside(r.caches("prod"), r.cache("prod"), 0.48), linked)) },
  { name: "elasticache-failover", window: wide(tab(r.cache("prod"))), act: `find("button", "Test failover").click(); await wait(400)` },
  { name: "api-gateway", window: wide(tab(beside(r.apis("prod"), r.api("prod"), 0.45), linked)) },
  { name: "api-calls", window: wide(tab(r.apiRequests("prod"))), act: `document.querySelector("tbody tr").click(); await wait(600)` },
  { name: "sns", window: wide(tab(beside(r.topics("prod"), r.topic("prod"), 0.45), linked)) },
  {
    name: "sns-send",
    window: window(tab(r.topic("dev"))),
    act: `const type = (field, value) => { field.value = value; field.dispatchEvent(new Event("input", { bubbles: true })); }; find("button", "Send").click(); await wait(400); type(document.querySelector("dialog textarea"), JSON.stringify({ orderId: "B-20418", dryRun: true }, null, 2)); find("dialog button", "Add attribute").click(); await wait(100); const [name, value] = document.querySelectorAll("dialog .pair input"); type(name, "type"); type(value, "created"); await wait(500)`,
  },
  { name: "parameters", window: wide(tab(beside(r.parameters("prod"), r.parameter("prod"), 0.5), linked)) },
  { name: "parameter-comparison", window: window(tab(r.parameterComparison("dev", "prod"))) },
  { name: "secrets", window: wide(tab(beside(r.secrets("prod"), r.secret("prod"), 0.5), linked)), act: `[...document.querySelectorAll(".bar button")].find((button) => button.textContent.trim() === "Show").click(); await wait(500)` },
  { name: "dashboard", window: window(tab(r.dashboard("prod"))) },
  { name: "own-dashboard", window: window(tab(r.own())) },
  { name: "logs", window: wide(tab(beside(r.logGroups("prod"), r.logGroup("prod"), 0.34), linked)) },
  { name: "search", window: window(tab(r.executions("prod"))), act: `find("header button", "⌘F").click(); await wait(300); const input = find("dialog input"); input.value = "order"; input.dispatchEvent(new Event("input", { bubbles: true })); await wait(1200)` },
  { name: "confirm", window: window(tab(r.service("prod"))), act: `find("button", "Scale").click()` },
  { name: "settings", hash: "settings/dev", width: 940, height: 740, dialog: true },
  { name: "add-stage", hash: "addStage", width: 800, height: 620, dialog: true },
  { name: "classic", style: "classic", window: window(tab(r.cluster("dev"))) },
  { name: "dark", theme: "dark", window: window(tab(beside(r.machines("prod"), r.executions("prod"), 0.36), linked)) },
];
