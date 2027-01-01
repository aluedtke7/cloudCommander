// Answers the calls of the page with made-up data, as Go would. Accounts are those of the AWS documentation.
const now = Date.now();
const minute = 60_000, hour = 60 * minute, day = 24 * hour;
/** A time in the past. */
const ago = (ms) => new Date(now - ms).toISOString();
const ahead = (ms) => ago(-ms);
const region = "eu-central-1";

const login = (roleName) => ({ method: "sso", startUrl: "https://example.awsapps.com/start", ssoRegion: region, roleName });
const devStage = { id: "dev", name: "DEV", color: "teal", accountId: "111122223333", region, protection: "confirm", login: login("Developer") };
const prodStage = { id: "prod", name: "PROD", color: "orange", accountId: "444455556666", region, protection: "type", login: login("Operator") };
const stages = [devStage, prodStage];
const account = (stage) => stages.find((s) => s.id === stage).accountId;
const arn = (service, stage, rest) => `arn:aws:${service}:${region}:${account(stage)}:${rest}`;

/** Numbers that look random, but are the same every time. */
function noise(seed) {
  let x = seed * 2654435761;
  return () => ((x = Math.imul(x ^ (x >>> 15), 2246822519) + 0x9e3779b9) >>> 0) / 2 ** 32;
}
const seedOf = (text) => [...text].reduce((sum, c) => (sum * 31 + c.charCodeAt(0)) >>> 0, 7);
/** A curve around a base with some waves, never negative. */
function curve(seed, count, base, spread) {
  const random = noise(seedOf(seed));
  return Array.from({ length: count }, (_, i) => Math.max(0, base + spread * (Math.sin(i / 3.5 + seedOf(seed)) * 0.6 + random() - 0.5)));
}
const hex = (seed, length) => {
  const random = noise(seedOf(seed));
  return Array.from({ length }, () => Math.floor(random() * 16).toString(16)).join("");
};
const uuid = (seed) => hex(seed, 32).replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, "$1-$2-$3-$4-$5");

// Step Functions

export const machine = (stage, name = "order-fulfillment") => arn("states", stage, `stateMachine:${name}`);
const machineNames = ["customer-mailing", "invoice-export", "nightly-import", "order-fulfillment", "product-sync"];
const executionArn = (stage, id, name = "order-fulfillment") => arn("states", stage, `execution:${name}:${id}`);
export const failedExecution = (stage) => executionArn(stage, "order-20418");
const counts = (succeeded, failed = 0, running = 0) => ({ succeeded, failed, aborted: 0, running, started: 0 });

function executions(stage, name) {
  const prod = stage === "prod";
  const statuses = prod ? { 0: "RUNNING", 1: "RUNNING", 6: "FAILED" } : { 0: "RUNNING", 2: "FAILED", 9: "ABORTED", 14: "FAILED" };
  const [latest, pause] = prod ? [871306, 13] : [20420, 47];
  return Array.from({ length: prod ? 104 : 26 }, (_, i) => {
    const started = i * pause * minute + (prod ? 2 : 6) * minute;
    const status = statuses[i] ?? "SUCCEEDED";
    return {
      arn: executionArn(stage, `order-${latest - i}`, name), name: `order-${latest - i}`, status, started: ago(started),
      stopped: status === "RUNNING" ? null : ago(started - (3 + (i % 5)) * minute - i * 1700), redrives: i === 5 ? 1 : 0,
    };
  });
}
function summary(execution) {
  const failed = execution.status === "FAILED", running = execution.status === "RUNNING";
  const steps = [{ step: "Render documents", counts: counts(2) }, { step: "Pack parcels", counts: failed ? counts(0, 1) : running ? counts(0, 0, 1) : counts(1) }];
  if (Number(execution.name.slice(-1)) % 4 === 3) return { steps: [], total: 0, approximate: false, executions: [], executionTotal: 0, executionsApproximate: false };
  return { steps, total: 3, approximate: false, executions: running ? [] : [{ step: "Export invoice", counts: counts(1) }], executionTotal: running ? 0 : 1, executionsApproximate: false };
}
const input = { orderId: "20418", customer: { id: "C-1042", country: "DE" }, items: [{ sku: "LAMP-01", quantity: 2 }, { sku: "DESK-07", quantity: 1 }], express: true };
const taskArn = (stage, seed) => arn("ecs", stage, `task/shop/${hex(seed, 32)}`);
const definition = (stage, name, revision) => arn("ecs", stage, `task-definition/${name}:${revision}`);

function flow(stage) {
  const state = (name, type, next = [], rest = {}) => ({ name, type, service: "", action: "", function: "", next, flows: [], distributed: false, ...rest });
  const to = (name, kind = "next") => ({ to: name, kind });
  const lambda = (name) => ({ service: "lambda", action: "invoke", function: arn("lambda", stage, `function:${name}`) });
  const ecs = { service: "ecs", action: "runTask.sync" };
  return {
    startAt: "Check order",
    states: [
      state("Check order", "Task", [to("In stock?")], lambda("check-order")),
      state("In stock?", "Choice", [to("Render documents", "choice"), to("Reorder")]),
      state("Reorder", "Task", [], { service: "sqs", action: "sendMessage" }),
      state("Render documents", "Task", [to("Pack parcels")], ecs),
      state("Pack parcels", "Task", [to("Export invoice"), to("Report failure", "catch")], ecs),
      state("Export invoice", "Task", [], { service: "states", action: "startExecution.sync:2" }),
      state("Report failure", "Task", [], lambda("notify-support")),
    ],
  };
}

function detail(stage, id) {
  const base = now - 100 * minute;
  const at = (seconds) => new Date(base + seconds * 1000).toISOString();
  const step = (name, status, from, until, rest = {}) => ({
    name, status, caught: false, runs: status === "waiting" ? 0 : 1, retries: 0, started: from === null ? null : at(from), stopped: until === null ? null : at(until), next: [], error: "", cause: "",
    tasks: [], counts: counts(0), executions: [], executionCounts: counts(0), invocations: [], mapRun: null, ...rest,
  });
  const task = (seed, name, revision, from, until, exitCode = 0) => ({
    arn: taskArn(stage, seed), cluster: arn("ecs", stage, "cluster/shop"), definition: definition(stage, name, revision), state: exitCode ? "failed" : "succeeded", started: at(from), stopped: at(until),
    reason: "Essential container in task exited", containers: [{ name, exitCode, reason: "" }], run: 0, input: JSON.stringify(input), output: exitCode ? "" : '{"pages":3}',
  });
  const invocation = (name, from, until) => ({ function: arn("lambda", stage, `function:${name}`), requestId: uuid(name), state: "succeeded", started: at(from), stopped: at(until), run: 0 });
  const steps = [
    step("Check order", "succeeded", 0, 1.4, { next: ["In stock?"], invocations: [invocation("check-order", 0, 1.4)] }),
    step("In stock?", "succeeded", 1.4, 1.5, { next: ["Render documents"] }),
    step("Reorder", "waiting", null, null),
    step("Render documents", "succeeded", 1.5, 74, { next: ["Pack parcels"], tasks: [task("render", "document-renderer", 18, 2, 73)], counts: counts(1) }),
    step("Pack parcels", "failed", 74, 215, {
      caught: true, retries: 1, next: ["Report failure"], error: "States.TaskFailed", cause: "Essential container in task exited (exit code 1)",
      tasks: [task("pack-1", "parcel-packer", 42, 75, 140, 1), task("pack-2", "parcel-packer", 42, 150, 214, 1)], counts: counts(0, 2),
    }),
    step("Export invoice", "waiting", null, null),
    step("Report failure", "succeeded", 215, 216.1, { invocations: [invocation("notify-support", 215, 216.1)] }),
  ];
  return {
    execution: { arn: id, name: id.split(":").at(-1), status: "FAILED", started: at(0), stopped: at(216.3), redrives: 0 }, stateMachine: machine(stage), mapRun: "", redrivable: true,
    error: "States.TaskFailed", cause: "Essential container in task exited (exit code 1)", flow: flow(stage), steps,
    summary: { steps: [{ step: "Render documents", counts: counts(1) }, { step: "Pack parcels", counts: counts(0, 2) }], total: 3, approximate: false, executions: [], executionTotal: 0, executionsApproximate: false },
  };
}

// Logs

const logGroupNames = [["/aws/lambda/check-order", 30], ["/aws/lambda/notify-support", 30], ["/aws/lambda/resize-images", 14], ["/aws/lambda/sync-prices", 30], ["/ecs/document-renderer", 90], ["/ecs/parcel-packer", 90], ["/ecs/shop-api", 90], ["/ecs/shop-web", 30], ["/ecs/worker", 14]];
function packerLog(end) {
  const lines = [
    ["INFO", "parcel-packer 2.8.1 started"], ["INFO", "connected to the label service"],
    ["INFO", '{"event":"order loaded","orderId":"20418","items":2}'], ["INFO", "packing LAMP-01 (2 pieces) into box S"], ["INFO", "packing DESK-07 (1 piece) into box L"],
    ["WARN", "label service answered after 4.8 s, limit is 5.0 s"], ["INFO", "requesting labels for 2 parcels"], ["WARN", "label service did not answer, attempt 1 of 3"],
    ["WARN", "label service did not answer, attempt 2 of 3"], ["WARN", "label service did not answer, attempt 3 of 3"],
    ["ERROR", '{"event":"packing failed","orderId":"20418","reason":"timeout while creating a label","service":"labels.example.com"}'], ["INFO", "releasing 2 parcels"], ["INFO", "shutting down with exit code 1"],
  ];
  return lines.map(([level, message], i) => ({ time: new Date(end - (lines.length - i) * 5200).toISOString(), message: message.startsWith("{") ? message.replace("{", `{"level":"${level}",`) : `${level} ${message}` }));
}
const apiLog = () =>
  Array.from({ length: 60 }, (_, i) => {
    const status = i === 41 ? 502 : i % 17 === 6 ? 404 : 200;
    const level = status === 502 ? "ERROR" : status === 404 ? "WARN" : "INFO";
    const path = ["/cart", "/products/LAMP-01", "/checkout", "/products", "/orders/20418"][i % 5];
    return { time: ago((60 - i) * 7300), message: JSON.stringify({ level, method: i % 5 === 2 ? "POST" : "GET", path, status, ms: Math.round(curve("ms", 60, 80, 90)[i] + 12) }) };
  });
const page = (lines) => ({ lines, older: "", newer: "", complete: true, missing: false });

// ECS

const cluster = (stage) => arn("ecs", stage, "cluster/shop");
const serviceArn = (stage, name) => arn("ecs", stage, `service/shop/${name}`);
function services(stage) {
  const prod = stage === "prod";
  const service = (name, revision, desired, rest = {}) => ({ arn: serviceArn(stage, name), name, status: "ACTIVE", definition: `${name}:${revision}`, launchType: "FARGATE", desired, running: desired, pending: 0, rollout: "COMPLETED", deployed: ago((2 + revision % 7) * day), ...rest });
  return [
    service("shop-api", prod ? 118 : 121, prod ? 6 : 2, prod ? {} : { rollout: "IN_PROGRESS", pending: 1, deployed: ago(4 * minute) }), service("shop-web", prod ? 87 : 88, prod ? 4 : 1),
    service("search", 33, prod ? 3 : 1), service("worker", prod ? 54 : 55, prod ? 5 : 1, prod ? { running: 4 } : {}),
  ];
}
function ecsTasks(stage, name) {
  const task = (service, revision, i, rest = {}) => ({
    arn: taskArn(stage, `${stage}-${service}-${i}`), state: "running", definition: `${service}:${revision}`, service, startedBy: "", cpu: "512", memory: "1024", zone: `${region}${"abc"[i % 3]}`, health: "HEALTHY",
    created: ago((i + 3) * 5 * hour), started: ago((i + 3) * 5 * hour - 40_000), stopped: null, reason: "", containers: [{ name: service, status: "RUNNING", exitCode: null, reason: "" }], ...rest,
  });
  const all = services(stage).flatMap((s) => Array.from({ length: s.running }, (_, i) => task(s.name, Number(s.definition.split(":")[1]), i)));
  all.push(task("parcel-packer", 42, 8, { arn: taskArn(stage, "pack-2"), service: "", state: "failed", health: "UNKNOWN", created: ago(98 * minute), started: ago(97.5 * minute), stopped: ago(96.4 * minute), reason: "Essential container in task exited", containers: [{ name: "parcel-packer", status: "STOPPED", exitCode: 1, reason: "" }] }));
  return { tasks: name ? all.filter((t) => t.service === name) : all, limited: false };
}
function serviceDetail(stage, id) {
  const info = services(stage).find((s) => s.arn === id) ?? services(stage)[0];
  const revision = Number(info.definition.split(":")[1]);
  const event = (minutes, message) => ({ id: uuid(message + minutes), time: ago(minutes * minute), message: `(service ${info.name}) ${message}` });
  const deployment = (i, status, from, rest = {}) => ({ id: `d${i}`, status, definition: `${info.name}:${revision - i}`, current: i === 0, started: ago(from), finished: ago(from - 5 * minute), reason: "", ...rest });
  return {
    info, tasks: ecsTasks(stage, info.name), historyError: "",
    deployments: [deployment(0, "SUCCESSFUL", 2 * day), deployment(1, "SUCCESSFUL", 6 * day), deployment(2, "ROLLBACK_SUCCESSFUL", 7 * day, { reason: "Service deployment rolled back because the circuit breaker threshold was exceeded." }), deployment(3, "SUCCESSFUL", 12 * day)],
    events: [event(35, "has reached a steady state."), event(396, "has reached a steady state."), event(410, "registered 1 targets in target-group shop-api"), event(412, "has started 1 tasks."), event(415, "has stopped 1 running tasks: scaling activity initiated by deployment."), event(2885, "deployment completed.")],
    config: { cpu: "512", memory: "1024", minimumPercent: 100, maximumPercent: 200, circuitBreaker: true, rollback: true, logGroups: [`/ecs/${info.name}`], targetGroups: [arn("elasticloadbalancing", stage, "targetgroup/shop-api/0123456789abcdef")] },
  };
}
function revision(name) {
  const number = Number(name.split(":").at(-1));
  const content = {
    cpu: "512", memory: number > 117 ? "1024" : "2048", networkMode: "awsvpc",
    containerDefinitions: { "shop-api": { image: `111122223333.dkr.ecr.${region}.amazonaws.com/shop/api:2.${number - 90}.0`, essential: true, environment: { LOG_LEVEL: number > 117 ? "info" : "debug", CACHE_TTL: "300", ...(number > 117 && { CHECKOUT_V2: "true" }) }, portMappings: [{ containerPort: 8080, protocol: "tcp" }], secrets: { DATABASE_URL: "shop/database" } } },
  };
  return { registered: ago((125 - number) * day), registeredBy: "deploy", content: JSON.stringify(content) };
}

// Lambda

const functionArn = (stage, name) => arn("lambda", stage, `function:${name}`);
function functions(stage) {
  const f = (name, runtime, memory, rest = {}) => ({ arn: functionArn(stage, name), name, description: "", runtime, container: !runtime, outdated: false, architecture: "arm64", handler: "bootstrap", memory, timeout: 30, role: `arn:aws:iam::${account(stage)}:role/${name}`, logGroup: `/aws/lambda/${name}`, modified: ago((seedOf(name) % 40) * day + hour), ...rest });
  return [
    f("check-order", "provided.al2023", 256, { description: "Checks the stock and the address of an order" }), f("notify-support", "nodejs24.x", 256, { handler: "index.handler" }), f("resize-images", "", 1536, { timeout: 120 }),
    f("sync-prices", "python3.13", 512, { handler: "main.handler", timeout: 300 }), f("track-parcels", "nodejs18.x", 256, { handler: "index.handler", outdated: true, architecture: "x86_64" }), f("warehouse-webhook", "python3.13", 256, { handler: "app.handler" }),
  ];
}
function lambdaNumbers(id) {
  const name = id.split(":").at(-1);
  const calls = curve(name, 24, 60 + (seedOf(name) % 140), 60).map(Math.round);
  const errors = calls.map((_, i) => (name === "sync-prices" && i % 9 === 4 ? 3 : name === "check-order" && i === 17 ? 2 : 0));
  const sum = (all) => all.reduce((a, b) => a + b, 0);
  return { calls: sum(calls), errors: sum(errors), throttled: name === "resize-images" ? 4 : 0, p95: 120 + (seedOf(name) % 900), callHistory: calls, errorHistory: errors };
}
function invocations(stage) {
  return Array.from({ length: 30 }, (_, i) => {
    const started = i * 11 * minute + 90_000, duration = 90 + (seedOf(`d${i}`) % 260);
    return { requestId: uuid(`call-${i}`), stream: `2026/01/01/[$LATEST]${hex(`stream${i % 3}`, 32)}`, outcome: i === 3 ? "failed" : i === 11 ? "timeout" : "ended", started: ago(started), ended: ago(started - duration), duration, init: i % 8 === 1 ? 212 : 0, memoryUsed: 71 + (i % 9) };
  });
}

// ECR

const repositoryNames = ["shop/api", "shop/web", "shop/worker", "tools/document-renderer", "tools/parcel-packer"];
const repository = (stage, name) => ({ arn: arn("ecr", stage, `repository/${name}`), name, uri: `${account(stage)}.dkr.ecr.${region}.amazonaws.com/${name}`, registry: account(stage) });
const repositoryAt = (stage, id) => repository(stage, id.replace(/^.*:repository\//, ""));
const image = (name, i) => ({ digest: `sha256:${hex(`${name}-${i}`, 64)}`, tags: i === 4 ? [] : [`2.${31 - i}.0`, ...(i === 0 ? ["latest"] : [])], pushed: ago((i * 3 + 1) * day), size: 84_000_000 + (seedOf(`${name}${i}`) % 9_000_000), index: false, attached: false });
const scan = (name) => ({ state: "done", reason: "", critical: name === "tools/parcel-packer" ? 1 : 0, high: name === "shop/web" || name === "tools/parcel-packer" ? 3 : 0, medium: seedOf(name) % 7, low: seedOf(name) % 11, other: 0, completed: ago(day) });
function placements(repo, ids) {
  return ids.map((stageId) => {
    const behind = stageId === "prod" ? ({ "shop/api": 3, "shop/web": 1, "tools/parcel-packer": 2 }[repo.name] ?? 0) : 0;
    const service = repo.name === "shop/web" ? "shop-web" : repo.name === "shop/worker" ? "worker" : repo.name === "shop/api" ? "shop-api" : "";
    const use = { kind: service ? "service" : "task", name: service || repo.name.split("/")[1], arn: service ? serviceArn(stageId, service) : "", cluster: cluster(stageId), tasks: stageId === "prod" ? 4 : 1, aliases: [], address: `${repo.uri}:2.${31 - behind}.0`, digest: image(repo.name, behind).digest };
    return { stageId, error: "", versions: [{ tag: `2.${31 - behind}.0`, digest: use.digest, byTag: false, behind, uses: [use] }] };
  });
}
const findings = [["CVE-2026-0001", "CRITICAL", "openssl", "3.0.13", "3.0.15"], ["CVE-2026-0002", "HIGH", "curl", "8.5.0", "8.9.1"], ["CVE-2026-0003", "HIGH", "zlib", "1.3.0", "1.3.1"], ["CVE-2026-0004", "MEDIUM", "expat", "2.6.1", ""]];

// EC2

function instances(stage) {
  const check = (kind, state = "passed") => ({ kind, state, since: null });
  const instance = (n, name, type, state = "running", rest = {}) => ({
    id: `i-${hex(`${stage}${name}`, 17)}`, name, label: "", state, type, architecture: type.startsWith("t4g") || type.startsWith("m7g") ? "arm64" : "x86_64", privateIp: `10.0.${n}.${20 + n * 7}`, publicIp: n === 1 ? "203.0.113.10" : "", group: "",
    tags: [{ key: "Name", value: name }, { key: "team", value: "shop" }], launched: ago((n * 9 + 2) * day), checks: state === "running" ? [check("system"), check("instance"), check("volumes")] : [], ...rest,
  });
  return [
    instance(1, "bastion", "t4g.micro"), instance(2, "build-runner-1", "m7g.xlarge"), instance(3, "build-runner-2", "m7g.xlarge", "stopped"),
    instance(4, "monitoring", "t4g.medium"), instance(5, "warehouse-gateway", "t3.small", "running", { checks: [check("system"), { kind: "instance", state: "failed", since: ago(38 * minute) }, check("volumes")] }),
  ];
}
function instanceDetail(stage, id) {
  const instance = instances(stage).find((i) => i.id === id) ?? instances(stage)[1];
  return {
    instance, checksError: "", reason: "", platform: "Linux/UNIX", spot: false, zone: `${region}a`, vpc: `vpc-${hex("vpc", 17)}`, subnet: `subnet-${hex("subnet", 17)}`, key: "", profile: `arn:aws:iam::${account(stage)}:instance-profile/build-runner`, securityGroups: ["build-runners", "monitoring-agents"],
    hardware: { vcpu: 4, memory: 16384, instanceStore: false }, hardwareError: "", imageId: `ami-${hex("ami", 17)}`, image: { name: "al2023-ami-2023-arm64", created: ago(48 * day) }, imageError: "",
    volumes: [{ id: `vol-${hex("root", 17)}`, device: "/dev/xvda", type: "gp3", size: 30, encrypted: true, deletedWithInstance: true }, { id: `vol-${hex("cache", 17)}`, device: "/dev/sdf", type: "gp3", size: 200, encrypted: true, deletedWithInstance: false }], volumesError: "",
  };
}

// SQS

const queueUrl = (stage, name) => `https://sqs.${region}.amazonaws.com/${account(stage)}/${name}`;
function queues(stage) {
  const queue = (name, ready, rest = {}) => ({
    url: queueUrl(stage, name), name, arn: arn("sqs", stage, name), fifo: name.endsWith(".fifo"), ready, inFlight: ready % 7, delayed: 0, deadLetter: null, sources: [], consumers: [], hidden: 60, retention: 4 * 86400, delay: 0, contentDeduplication: false, kmsKey: "", encrypted: true, created: ago(200 * day), error: "", ...rest,
  });
  const consumer = (name) => [{ arn: functionArn(stage, name), name, batchSize: 10, disabled: false }];
  const dead = (name) => ({ url: queueUrl(stage, name), name, maxReceives: 5 });
  return [
    queue("image-uploads", 0, { consumers: consumer("resize-images") }), queue("orders", 184, { deadLetter: dead("orders-dead"), consumers: consumer("check-order") }), queue("orders-dead", 7, { retention: 14 * 86400, sources: [{ url: queueUrl(stage, "orders"), name: "orders" }] }),
    queue("parcel-events.fifo", 12, { deadLetter: dead("parcel-events-dead.fifo"), consumers: consumer("track-parcels") }), queue("parcel-events-dead.fifo", 0, { sources: [{ url: queueUrl(stage, "parcel-events.fifo"), name: "parcel-events.fifo" }] }), queue("price-updates", 3, { consumers: consumer("sync-prices") }),
  ];
}
const queueAt = (stage, url) => queues(stage).find((q) => q.url === url) ?? queues(stage)[1];

// SNS

const topicArn = (stage, name) => arn("sns", stage, name);
const target = (stage, protocol, name, endpoint, rest = {}) => ({ arn: `${topicArn(stage, "x")}:${hex(name, 8)}`, protocol, name, endpoint, pending: false, owner: account(stage), ...rest });
const toQueue = (stage, name) => target(stage, "sqs", name, arn("sqs", stage, name));
const toFunction = (stage, name) => target(stage, "lambda", name, functionArn(stage, name));
const toEmail = (stage, name, pending = false) => target(stage, "email", name, name, { pending });
const toHost = (stage, name) => target(stage, "https", name, `https://${name}/events`);
function topics(stage) {
  const topic = (name, subscriptions, others = null) => ({ arn: topicArn(stage, name), name, fifo: name.endsWith(".fifo"), subscriptions, others });
  return [
    topic("customer-changed", [toFunction(stage, "sync-prices"), toHost(stage, "crm.example.com")]), topic("deploy-finished", [toFunction(stage, "check-order")]), topic("image-uploaded", [toQueue(stage, "image-uploads")]),
    topic("ops-alerts", [toFunction(stage, "check-order"), toEmail(stage, "ops@example.com"), toEmail(stage, "on-call@example.com", true)]),
    topic("order-events", [toQueue(stage, "orders"), toQueue(stage, "order-metrics"), toFunction(stage, "check-order"), toQueue(stage, "fraud-check"), toHost(stage, "partner.example.com")]),
    topic("parcel-events.fifo", [toQueue(stage, "parcel-events.fifo")]), topic("payment-events", [toQueue(stage, "payments"), toQueue(stage, "fraud-check")]), topic("price-changed", [], 0), topic("stock-low", [toQueue(stage, "price-updates")]),
  ];
}
const topicLoad = { "customer-changed": 12, "deploy-finished": 0.1, "image-uploaded": 5, "ops-alerts": 0.1, "order-events": 36, "parcel-events.fifo": 27, "payment-events": 18, "price-changed": 7 };
const published = (name) => curve(name, 36, topicLoad[name] ?? 0, topicLoad[name] ?? 0).map(Math.round);
const failedDeliveries = (name) => Array.from({ length: 36 }, (_, i) => (name === "order-events" && i > 21 ? 1 + (i % 4) : 0));
function topicDetails(stage, id) {
  const topic = topics(stage).find((t) => t.arn === id) ?? topics(stage)[4];
  const dead = (name, messages) => ({ arn: arn("sqs", stage, name), name, url: queueUrl(stage, name), messages, error: "" });
  const more = { "order-events": [
    { filterPolicy: '{"type":["created"]}' }, {}, { filterPolicy: '{"type":["created","shipped"]}' },
    { filterPolicy: '{"amount":[{"numeric":[">",500]}]}', deadLetter: dead("fraud-check-dead", 0) }, { filterPolicy: '{"partner":["true"]}', deadLetter: dead("partner-dead", 38) },
  ] }[topic.name] ?? [];
  return {
    topic: { arn: topic.arn, name: topic.name, fifo: topic.fifo }, displayName: "", owner: account(stage), kmsKey: "alias/aws/sns", contentDeduplication: false, more: false, alarms: [{ name: "orders-failed-high", state: "OK" }], subscriptionsError: "", alarmsError: "",
    subscriptions: topic.subscriptions.map((s, i) => ({ ...s, filterPolicy: "", filterScope: "MessageAttributes", raw: false, deadLetter: null, error: "", ...more[i] })),
  };
}

// DynamoDB

const tableKey = (name, type = "S") => ({ name, type });
function tables(stage) {
  const reader = (name) => ({ arn: functionArn(stage, name), name, batchSize: 100, disabled: false });
  const table = (name, partition, sort, items, size, rest = {}) => ({ name, arn: arn("dynamodb", stage, `table/${name}`), status: "ACTIVE", onDemand: true, capacity: null, items, size, keys: { partition: [tableKey(partition)], sort: sort ? [tableKey(sort)] : [] }, indexes: [], stream: "", consumers: [], error: "", ...rest });
  const read = (name, by) => ({ stream: `${arn("dynamodb", stage, `table/${name}`)}/stream/2026-12-01T08:00:00.000`, consumers: [reader(by)] });
  return [
    table("carts", "cartId", "", 84_120, 61e6, read("carts", "sync-prices")), table("customers", "customerId", "", 212_904, 318e6), table("feature-flags", "name", "", 38, 12e3), table("idempotency", "requestId", "", 1_402_118, 402e6),
    table("inventory-locks", "productId", "", 164, 48e3, { onDemand: false, capacity: { read: 20, write: 20 } }), table("orders", "orderId", "", 3_870_452, 6.1e9, { onDemand: false, capacity: { read: 100, write: 50 }, indexes: ["by-customer", "by-status"], ...read("orders", "check-order") }),
    table("price-history", "productId", "changedAt", 18_204_771, 22.4e9), table("sessions", "sessionId", "", 41_377, 29e6),
  ];
}
const tableLoad = { carts: [1940, 820], customers: [660, 41], "feature-flags": [5200, 0], idempotency: [310, 310], "inventory-locks": [90, 88], orders: [4700, 1800], "price-history": [120, 95], sessions: [2310, 1150] };
const orderThrottles = Array.from({ length: 36 }, (_, i) => (i < 30 ? 0 : [2, 3, 5, 8, 9, 11][i - 30]));
function tableNumbers(name) {
  const [reads, writes] = tableLoad[name] ?? [100, 50];
  const growing = (values) => (name === "orders" ? values.map((n, i) => n + i * 170) : values);
  return { reads: curve(`${name}r`, 36, reads * 5, reads).map(Math.round), writes: growing(curve(`${name}w`, 36, writes * 5, writes)).map(Math.round), throttled: name === "orders" ? orderThrottles : Array.from({ length: 36 }, () => 0) };
}
function tableDetails(stage, name) {
  const table = tables(stage).find((t) => t.name === name) ?? tables(stage)[5];
  const index = (name, partition, size) => ({ name, kind: "global", status: "ACTIVE", keys: { partition: [tableKey(partition)], sort: [tableKey("createdAt")] }, projection: "ALL", attributes: [], items: table.items, size, capacity: { read: 50, write: 20 } });
  return {
    table, created: ago(400 * day), indexes: table.indexes.length ? [index("by-customer", "customerId", 2.3e9), index("by-status", "status", 1.9e9)] : [], streamView: table.stream ? "NEW_AND_OLD_IMAGES" : "", expiry: "expiresAt",
    backup: { enabled: true, earliest: ago(35 * day), latest: ago(5 * minute), error: "" }, protected: true, infrequentAccess: false, kmsKey: "", replicas: [], consumersError: "", expiryError: "",
  };
}

const queries = [
  { table: "orders", index: "by-customer", scan: false, keys: [{ name: "customerId", type: "S", operator: "=", value: "C-50817", to: "" }, { name: "createdAt", type: "S", operator: "beginsWith", value: "2026-12", to: "" }], filters: [{ name: "status", type: "", operator: "=", value: "FAILED", to: "" }], descending: true },
  { table: "orders", index: "", scan: false, keys: [{ name: "orderId", type: "S", operator: "=", value: "B-20418", to: "" }], filters: [], descending: false },
];
function orderItems(stage) {
  return [["B-20418", "2026-12-30T14:02:11Z", 129.9, 3], ["B-20377", "2026-12-21T09:41:50Z", 64.5, 1], ["B-20193", "2026-12-08T18:27:03Z", 318, 5]].map(([id, created, total, positions]) =>
    JSON.stringify({
      orderId: { S: id }, customerId: { S: "C-50817" }, createdAt: { S: created }, status: { S: "FAILED" }, total: { N: total.toFixed(2) }, express: { BOOL: id === "B-20418" },
      executionArn: { S: machine(stage).replace("stateMachine", "execution") + `:order-${id.slice(2)}` }, queueUrl: { S: queueUrl(stage, "orders") },
      items: { L: Array.from({ length: positions }, (_, i) => ({ M: { sku: { S: `P-${1040 + i * 7}` }, quantity: { N: String(1 + (i % 2)) } } })) },
      address: { M: { city: { S: "Leipzig" }, country: { S: "DE" } } }, labels: { SS: ["gift", "web"] }, expiresAt: { N: "1830297600" },
    }),
  );
}

// RDS

const databaseArn = (stage, name, kind = "db") => arn("rds", stage, `${kind}:${name}`);
function databases(stage) {
  const database = (name, engine, version, storage, rest = {}) => ({ arn: databaseArn(stage, name, rest.isCluster ? "cluster" : "db"), name, isCluster: false, cluster: "", writer: false, engine, version, status: "available", restarts: null, storage, mostStorage: 0, maintenance: [], ...rest });
  const due = (rest) => ({ action: "system-update", description: "New operating system update is available", planned: null, forced: null, ...rest });
  const aurora = (name, rest) => database(name, "aurora-postgresql", "16.6", 0, rest);
  return [
    database("analytics", "postgres", "16.4", 500), database("billing", "mysql", "8.0.39", 200, { mostStorage: 1000, maintenance: [due({ forced: ahead(11 * day) })] }), database("customer", "postgres", "17.2", 200, { status: "backing-up" }),
    database("inventory", "postgres", "15.8", 200), aurora("orders", { isCluster: true, maintenance: [due({ action: "db-upgrade", description: "Minor version 16.8 is available" })] }), aurora("orders-1", { cluster: "orders", writer: true }), aurora("orders-2", { cluster: "orders" }),
    database("orders-archive", "postgres", "14.12", 100, { status: "stopped", restarts: ahead(3 * day) }), database("reports", "postgres", "16.4", 100), database("shop-sessions", "mariadb", "10.11.9", 50),
  ];
}
const databaseLoad = { analytics: [12, 9, 412], billing: [21, 46, 138], customer: [38, 61, 96], inventory: [34, 84, 11], "orders-1": [47, 168], "orders-2": [18, 44], reports: [6, 3, 71], "shop-sessions": [15, 28, 34] };
const databaseNumbers = (name) => ({ cpu: curve(`${name}c`, 36, databaseLoad[name][0], 8), connections: curve(`${name}n`, 36, databaseLoad[name][1], 5).map(Math.round) });
function storageOf(name) {
  const free = databaseLoad[name][2];
  const falling = name === "inventory";
  const history = Array.from({ length: 336 }, (_, i) => (free + (falling ? ((335 - i) * 2.75) / 24 : Math.sin(i / 12))) * 1024 ** 3);
  return { free: free * 1024 ** 3, history, start: ago(14 * day), step: 3600, full: falling ? ahead(4 * day) : null };
}
function databaseDetails(stage, id) {
  const all = databases(stage);
  const database = all.find((d) => d.arn === id);
  const host = (kind) => `${database.name}.${kind}c7example.${region}.rds.amazonaws.com`;
  return {
    database, members: database.isCluster ? all.filter((d) => d.cluster === database.name) : [], created: ago(700 * day), endpoint: host(database.isCluster ? "cluster-" : ""), readerEndpoint: database.isCluster ? host("cluster-ro-") : "", hosts: [], port: 5432, schema: database.name, user: "app_admin",
    secret: secretArn(stage, "billing/db"), class: database.isCluster ? "" : "db.t4g.large", zones: [`${region}b`, `${region}a`], standby: true, storageType: "gp3", encrypted: true, kmsKey: "", public: false, protected: true, autoUpgrade: true,
    backup: { days: 7, window: "01:30-02:00", latest: ago(4 * minute) }, maintenanceWindow: "sun:03:00-sun:03:30", certificateEnd: ahead(900 * day), logGroups: [`/aws/rds/${database.isCluster ? "cluster" : "instance"}/${database.name}/postgresql`], source: "", replicas: [], pending: [], needsRestart: false,
    clusterError: "", membersError: "", maintenanceError: "",
  };
}

// ElastiCache

const cacheArn = (stage, name, kind = "replicationgroup") => arn("elasticache", stage, `${kind}:${name}`);
function caches(stage) {
  const cache = (name, engine, version, rest = {}) => ({ arn: cacheArn(stage, name), name, form: "group", engine, version, status: "available", shards: 1, nodes: [], ...rest });
  const nodes = (name, shards, each) => Array.from({ length: shards * each }, (_, i) => {
    const shard = String(Math.floor(i / each) + 1).padStart(4, "0");
    return { cluster: shards > 1 ? `${name}-${shard}-00${(i % each) + 1}` : `${name}-00${i + 1}`, id: "0001", shard, role: i % each ? "replica" : "primary", zone: `${region}${"ab"[i % 2]}` };
  });
  return [
    cache("cart", "valkey", "8.1", { nodes: nodes("cart", 1, 2) }), cache("catalog", "valkey", "8.1", { shards: 2, nodes: nodes("catalog", 2, 2) }),
    cache("legacy-pages", "memcached", "1.6.22", { arn: cacheArn(stage, "legacy-pages", "cluster"), form: "cluster", shards: 0, nodes: [1, 2, 3].map((i) => ({ cluster: "legacy-pages", id: `000${i}`, shard: "", role: "", zone: `${region}a` })) }),
    cache("pricing", "valkey", "8.1", { arn: cacheArn(stage, "pricing", "serverlesscache"), form: "serverless", shards: 0 }), cache("rate-limits", "redis", "7.1.0", { status: "modifying", nodes: nodes("rate-limits", 1, 2) }),
    cache("search-suggest", "redis", "7.1.0", { nodes: nodes("search-suggest", 1, 1) }), cache("sessions", "redis", "7.1.0", { shards: 3, nodes: nodes("sessions", 3, 2) }),
  ];
}
const cacheLoad = { cart: [41, 98.2], catalog: [98, 71.4], "legacy-pages": [63, 88], pricing: [0, 94.7], "rate-limits": [9, 99.1], "search-suggest": [55, 91.3], sessions: [48, 97.5] };
function cacheNumbers(name) {
  const [memory, hits] = cacheLoad[name];
  const none = Array.from({ length: 36 }, () => null), zero = none.map(() => 0);
  const falling = name === "catalog";
  const ending = (values, last) => [...values.slice(0, -1), last];
  return {
    memory: name === "pricing" ? none : falling ? zero.map((_, i) => Math.min(98, 74 + i * 1.3)) : ending(curve(`${name}m`, 36, memory, 3), memory), bytes: name === "pricing" ? zero.map((_, i) => (1.1 + i / 360) * 1024 ** 3) : none,
    hitRate: falling ? zero.map((_, i) => (i < 20 ? 96 - (i % 3) * 0.4 : 96 - (i - 19) * 1.54)) : ending(curve(`${name}h`, 36, hits, 1).map((n) => Math.min(99.8, n)), hits), evictions: falling ? zero.map((_, i) => (i < 20 ? 0 : 130 + i * 4.8)) : name === "legacy-pages" ? zero.map((_, i) => (i === 9 ? 12 : 0)) : zero,
    pressure: falling ? { since: ago(80 * minute), earlier: false, before: 95.7, after: 83.1 } : null,
  };
}
function cacheDetails(stage, id) {
  const cache = caches(stage).find((c) => c.arn === id);
  return {
    cache, description: "", created: ago(500 * day), shards: Array.from({ length: cache.shards }, (_, i) => ({ id: `000${i + 1}`, slots: cache.shards > 1 ? `${i * 8192}-${i * 8192 + 8191}` : "", status: "available" })), endpoint: `clustercfg.${cache.name}.example.euc1.cache.amazonaws.com`, readerEndpoint: "", port: 6379, readerPort: 0, hosts: [],
    nodeType: "cache.r7g.large", failover: true, zones: true, policy: "allkeys-lru", encryptedStored: true, encryptedMoving: true, kmsKey: "", login: true, autoUpgrade: true, backup: { days: 3, window: "02:00-03:00" }, maintenanceWindow: "sun:03:00-sun:04:00", logGroups: [`/elasticache/${cache.name}/slow-log`], needsRestart: false, limits: null, clusterError: "", policyError: "",
  };
}

// API Gateway

function apiStages(stage) {
  const api = (name, kind, apiStage, addresses = []) => ({ id: hex(name, 10), name, kind, stage: apiStage, url: `https://${hex(name, 10)}.execute-api.${region}.amazonaws.com${apiStage === "$default" ? "" : `/${apiStage}`}`, addresses, private: false, sharedNumbers: false, error: "" });
  return [
    api("admin-api", "HTTP", "$default", ["admin.example.com"]), api("live-tracking", "WEBSOCKET", "live", ["live.example.com"]), api("partner-api", "REST", "v1", ["partner.example.com"]),
    api("partner-api", "REST", "v2", ["partner.example.com/v2"]), api("shop-api", "REST", "live", ["api.example.com"]), api("webhooks", "HTTP", "$default"),
  ];
}
const apiLoad = { "admin-api": 34, "live-tracking": 1060, "partner-api": 248, "shop-api": 5100, webhooks: 18 };
const apiLatency = { "admin-api": 96, "live-tracking": 41, "partner-api": 310, "shop-api": 2810, webhooks: 72 };
const shopFailures = Array.from({ length: 36 }, (_, i) => (i < 24 ? 0 : [8, 14, 20, 28, 35, 40, 44, 46, 43, 46, 45, 43][i - 24]));
function apiNumbers(name, apiStage) {
  const load = (apiLoad[name] ?? 20) / (apiStage === "v2" ? 4 : 1);
  return {
    calls: curve(name + apiStage, 36, load, load * 0.3).map(Math.round), clientErrors: curve(`${name}4xx`, 36, load / 100, load / 200).map(Math.round),
    serverErrors: name === "shop-api" ? shopFailures : Array.from({ length: 36 }, () => 0), p95: apiLatency[name] ?? 80,
  };
}
const apiRoutes = [["POST", "/orders", 6204, 409, 3000], ["GET", "/orders/{id}", 21870, 3, 210], ["POST", "/carts", 4733, 0, 120], ["POST", "/checkout", 1100, 0, 145], ["GET", "/products", 98411, 0, 88], ["GET", "/products/{id}", 51902, 0, 64]];
function apiDetails(stage, id) {
  const all = apiStages(stage);
  const found = all.find((a) => a.id === id) ?? all[4];
  const lambda = (name) => ({ kind: "lambda", name, arn: functionArn(stage, name), url: "" });
  const targets = {
    "/orders": lambda("check-order"), "/orders/{id}": lambda("check-order"), "/carts": lambda("sync-prices"), "/checkout": { kind: "stepfunctions", name: "order-fulfillment", arn: arn("states", stage, "stateMachine:order-fulfillment"), url: "" },
  };
  return {
    stage: found, stages: all.filter((a) => a.id === found.id).map((a) => a.stage), description: "", created: ago(300 * day), deployment: { id: "d1", description: "Checkout v2", created: ago(3 * day) }, autoDeploy: false, canary: 0,
    throttling: { rate: 500, burst: 1000 }, accessLog: { arn: arn("logs", stage, "log-group:/api/shop"), group: "/api/shop", format: "{}", readable: true, hasTargetId: true, hasLatency: true }, deploymentError: "", addressesError: "", routesError: "",
    routes: apiRoutes.map(([method, path]) => ({ method, path, target: targets[path] ?? { kind: "private", name: "shop-web", arn: "", url: "" }, authorization: path.startsWith("/products") ? "NONE" : "COGNITO_USER_POOLS", authorizer: path.startsWith("/products") ? "" : "customers", apiKey: false, metrics: true })),
  };
}
const timeoutLog = ({ requestId, started }) =>
  [
    [12, `START RequestId: ${requestId} Version: 42`], [31, '{"level":"INFO","message":"Check order","customer":"C-20418","items":3}'], [40, '{"level":"INFO","message":"Ask for the stock","service":"inventory"}'],
    [1544, '{"level":"WARN","message":"No answer, try again","service":"inventory","attempt":2}'], [3000, `${requestId} Task timed out after 3.00 seconds`], [3001, `REPORT RequestId: ${requestId}\tDuration: 3000.00 ms\tMax Memory Used: 118 MB\tStatus: timeout`],
  ].map(([ms, message]) => ({ time: new Date(Date.parse(started) + ms).toISOString(), message }));
function apiRequests() {
  return Array.from({ length: 28 }, (_, i) => {
    const other = i % 9 === 4;
    const [method, path] = other ? ["GET", "/orders/{id}"] : ["POST", "/orders"];
    const targetLatency = other ? 171 : 3000;
    const latency = targetLatency + 8 + (i % 7);
    const started = ago(i * 31_000 + (i % 5) * 4_300 + 4_000);
    const requestId = uuid(`request${i}`);
    return { id: String(i), started, logged: started, status: 502, method, path, called: other ? "/live/orders/20418" : "/live/orders", latency, targetLatency, error: "", ip: `203.0.113.${20 + (i % 6)}`, requestId, targetId: uuid(`target${i}`), entry: JSON.stringify({ requestId, httpMethod: method, resourcePath: path, status: 502, responseLatency: latency }) };
  });
}
// Task definitions

const families = ["customer-mailing", "invoice-export", "nightly-import", "parcel-packer", "shop-api", "shop-search", "shop-web", "shop-worker", "thumbnail-batch"];
function definitionOf(stage, family) {
  const revision = 121; // as in the list of revisions
  const large = seedOf(family) % 2 === 0;
  const image = (name, tag) => `111122223333.dkr.ecr.${region}.amazonaws.com/${name}:${tag}`;
  return {
    name: `${family}:${revision}`, family, revision, registered: ago((2 + (seedOf(family) % 60)) * day), registeredBy: role(stage, "deploy-pipeline"), cpu: large ? "1024" : "512", memory: large ? "2048" : "1024", networkMode: "awsvpc",
    launchTypes: ["FARGATE"], platform: "LINUX ARM64", taskRole: `arn:aws:iam::${account(stage)}:role/${family}-task`, executionRole: `arn:aws:iam::${account(stage)}:role/ecs-execution`,
    containers: [{ name: family, image: image(family.replace("-", "/"), "2.28.0"), essential: true, ports: ["8080/tcp"], logGroup: `/ecs/${family}` }, { name: "metrics", image: image("tools/metrics-agent", "1.9"), essential: false, ports: [], logGroup: "" }],
  };
}

// Parameter Store

const role = (stage, name) => `arn:aws:sts::${account(stage)}:assumed-role/${name}/session`;
function parameters(stage) {
  const prod = stage === "prod";
  const parameter = (name, value, number = 1, age = 200 * day, by = "terraform", type = "String") => ({ name, type, number, secret: type === "SecureString", value: type === "SecureString" ? null : value, changed: ago(age), changedBy: role(stage, by) });
  const secret = (name, number, age) => parameter(name, null, number, age, "Operator", "SecureString");
  return [
    parameter("/billing/currency", "EUR"), secret("/billing/provider-key", 2, 90 * day), parameter("/billing/reminder-days", prod ? "14" : "1", 3, 40 * day),
    parameter("/orders/allowed-countries", "DE,AT,CH", 2, 140 * day, "terraform", "StringList"), parameter("/orders/db/host", `orders.db.${stage}.example.com`, 3, 77 * day), parameter("/orders/db/name", "orders"),
    parameter("/orders/db/pool-size", prod ? "40" : "10", 7, 3 * hour, "deploy-pipeline"), parameter("/orders/db/user", "orders_app"), parameter("/orders/feature/express-checkout", prod ? "false" : "true", 4, 5 * day, "deploy-pipeline"),
    parameter("/orders/feature/gift-cards", "false"), ...(prod ? [] : [parameter("/orders/feature/pickup-points", "true", 1, 2 * day, "deploy-pipeline")]), parameter("/orders/log-level", prod ? "warn" : "debug", 6, 13 * day, "Operator"),
    secret("/orders/payment/api-key", 5, 9 * day), parameter("/orders/payment/endpoint", prod ? "https://pay.example.com/v2" : "https://pay-test.example.com/v2", 2, 180 * day), parameter("/orders/payment/retries", "3"),
    parameter("/shared/support-mail", "support@example.com"), parameter("/shared/time-zone", "Europe/Berlin"), parameter("/shipping/cut-off", "16:00", 2, 60 * day), secret("/shipping/label-token", 1, 30 * day),
  ];
}
const parameterAt = (stage, name) => parameters(stage).find((p) => p.name === name) ?? parameters(stage)[0];
const versionsOf = (p) => [{ ...p }, ...["20", "25", "20"].slice(0, p.number - 1).map((value, i) => ({ ...p, number: p.number - 1 - i, value: p.secret ? null : value, changed: ago((28 + 40 * i) * day), changedBy: p.changedBy.replace("deploy-pipeline", ["deploy-pipeline", "Operator", "terraform"][i]) }))];

// Secrets Manager

const secretArn = (stage, name) => arn("secretsmanager", stage, `secret:${name}-${hex(name, 6)}`);
function secrets(stage) {
  const rotation = (days, next, last) => ({ enabled: true, next: ago(-next * day), last: ago(last * day), function: functionArn(stage, "rotate-postgres"), days, schedule: `rate(${days} days)`, window: "2h" });
  const off = { enabled: false, next: null, last: null, function: "", days: null, schedule: "", window: "" };
  const secret = (name, changed, accessed, rest = {}) => ({ arn: secretArn(stage, name), name, description: "", created: ago(500 * day), changed: ago(changed * day), accessed: ago(accessed * day), deleted: null, rotation: off, owner: "", primaryRegion: "", kmsKey: "", ...rest });
  return [
    secret("billing/db", 35, 0, { description: "Login of the billing service", rotation: rotation(30, -5, 35) }), secret("billing/payment-provider", 201, 0), secret("checkout/wallet", 118, 0),
    secret("customer/db", 18, 0, { rotation: rotation(30, 12, 18) }), secret("email/smtp", 314, 1), secret("inventory/db", 25, 0, { rotation: rotation(30, 5, 25) }), secret("legacy/ftp", 490, 214),
    secret("old-shop/db", 434, 131, { deleted: ago(-10 * day) }), secret("orders/db", 11, 0, { rotation: rotation(30, 19, 11) }), secret("partner/api-token", 32, 3), secret("reports/warehouse", 28, 1, { rotation: rotation(90, 62, 28) }), secret("shipping/parcel-api", 169, 0),
  ];
}
const secretVersions = (secret) => {
  const version = (id, stage, days, accessed, unfinished = false) => ({ id: uuid(secret.name + id), stages: [stage], unfinished, created: ago(days * day), accessed: accessed === null ? null : ago(accessed * day) });
  const stuck = secret.name === "billing/db";
  return [...(stuck ? [version("c", "AWSPENDING", 5, null, true)] : []), version("b", "AWSCURRENT", 35, 0), version("a", "AWSPREVIOUS", 65, 34)];
};

const queueAge = { orders: 96, "orders-dead": 3 * 86400, "parcel-events.fifo": 14, "price-updates": 4 };
const messages = Array.from({ length: 4 }, (_, i) => ({ id: uuid(`message${i}`), receipt: `receipt${i}`, body: JSON.stringify({ orderId: String(20390 + i * 7), reason: "address incomplete", country: ["DE", "AT", "CH", "DE"][i] }), sent: ago((i * 7 + 3) * hour), receives: 6, group: "", attributes: [{ name: "source", value: "shop-web" }] }));

// Dashboards

const lengthOf = (range) => (range?.from ? new Date(range.to) - new Date(range.from) : (range?.hours || 24) * hour);
function points(seed, range, base, spread, count = 48) {
  const length = lengthOf(range), step = length / count;
  return { start: now - length, end: now, step: Math.round(step / 1000), points: curve(seed, count, base, spread).map((value, i) => ({ at: Math.round(now - length + i * step), value })) };
}
const axis = { min: null, max: null, label: "" };
const widget = (kind, x, y, width, height, title, rest = {}) => ({ kind, x, y, width, height, title, region: "", problem: "", markdown: "", metrics: [], view: "timeSeries", stacked: false, whole: false, lines: [], axes: { left: axis, right: axis }, alarms: [], query: "", language: "", ...rest });
/** The made-up metrics carry their numbers in the namespace, so that numbersOf finds them. */
const metric = (label, base, spread) => ({ id: "", expression: "", namespace: `${base}|${spread}`, name: label, dimensions: [], stat: "Average", period: 300, region: "", account: "", label, color: "", right: false, hidden: false });
const alarmArn = (stage, name) => arn("cloudwatch", stage, `alarm:${name}`);
const alarms = (stage) => [["orders-waiting", "ALARM", 22], ["checkout-errors", "OK", 4000], ["shop-api-cpu", "OK", 9000], ["parcel-packer-failures", stage === "prod" ? "OK" : "ALARM", 96]].map(([name, state, since]) => ({ arn: alarmArn(stage, name), name, state, since: ago(since * minute), reason: "Threshold Crossed: 3 datapoints were greater than the threshold." }));
const shopDashboard = (stage) => [
  widget("metric", 0, 0, 6, 4, "Orders", { view: "singleValue", whole: true, metrics: [metric("Orders", 1284, 0)] }), widget("metric", 6, 0, 6, 4, "Failed payments", { view: "singleValue", whole: true, metrics: [metric("Failed payments", 9, 0)] }),
  widget("alarm", 12, 0, 12, 4, "Alarms", { alarms: alarms(stage).map((a) => a.arn) }),
  widget("metric", 0, 4, 12, 7, "Requests per minute", { metrics: [metric("shop-api", 420, 260), metric("shop-web", 260, 160), metric("search", 120, 90)] }),
  widget("metric", 12, 4, 12, 7, "Response time (ms)", { metrics: [metric("p50", 60, 30), metric("p95", 210, 120)], lines: [{ value: 320, label: "Limit", right: false }] }),
  widget("log", 0, 11, 24, 6, "Slowest requests", { view: "table", query: "fields @timestamp, path, ms | sort ms desc | limit 5" }),
];
export const ownId = "shop-health";
const own = () => {
  const both = ["dev", "prod"];
  const tile = (kind, metricName, view, width, resource) => ({ id: `${kind}-${metricName}-${view}`, kind, stages: both, resource, metric: metricName, view, width, widget: null });
  const res = (kind, name, parent = "") => ({ kind, id: name, name, parent });
  return [{ id: ownId, name: "Shop health", hours: 24, from: null, to: null, tiles: [
    tile("queue", "ready", "number", 1, res("queue", "orders")), tile("function", "errors", "number", 1, res("function", "check-order")), tile("service", "tasks", "number", 1, res("service", "shop-api", cluster("dev"))), tile("queue", "age", "number", 1, res("queue", "orders")),
    tile("function", "calls", "chart", 2, res("function", "check-order")), tile("alarms", "", "list", 2, null), tile("executions", "", "list", 4, res("stateMachine", "order-fulfillment")),
  ] }];
};
/** What Go does for the resource of a tile in another stage: the same name there. */
function trend(stage, kind, resource, name, range) {
  const [base, spread] = { ready: [stage === "prod" ? 160 : 8, 60], errors: [0.04, 0.4], calls: [stage === "prod" ? 210 : 45, 80], tasks: [stage === "prod" ? 6 : 2, 0], age: [stage === "prod" ? 90 : 12, 20] }[name] ?? [40, 20];
  const all = points(`${stage}${kind}${name}`, range, base, spread);
  all.points = all.points.map((p) => ({ ...p, value: Math.round(p.value) }));
  const values = all.points.map((p) => p.value);
  return { ...all, value: name === "calls" || name === "errors" ? values.reduce((a, b) => a + b, 0) : values.at(-1) };
}

function resources(stage, kind) {
  const list = (names, id, parent = "") => names.map((name) => ({ kind, id: id(name), name, parent }));
  switch (kind) {
    case "stateMachine": return list(machineNames, (n) => machine(stage, n));
    case "cluster": return list(["shop", "tools"], (n) => arn("ecs", stage, `cluster/${n}`));
    case "service": return list(services(stage).map((s) => s.name), (n) => serviceArn(stage, n), cluster(stage));
    case "function": return list(functions(stage).map((f) => f.name), (n) => functionArn(stage, n));
    case "repository": return list(repositoryNames, (n) => repository(stage, n).arn);
    case "instance": return instances(stage).map((i) => ({ kind, id: i.id, name: i.name, parent: "" }));
    case "parameter": return list(parameters(stage).map((p) => p.name), (n) => n);
    case "taskDefinition": return list(families, (n) => n);
    case "secret": return list(secrets(stage).filter((s) => !s.deleted).map((s) => s.name), (n) => secretArn(stage, n));
    case "topic": return list(topics(stage).map((t) => t.name), (n) => topicArn(stage, n));
    case "cache": return caches(stage).map((c) => ({ kind, id: c.arn, name: c.name, parent: "" }));
    case "database": return databases(stage).map((d) => ({ kind, id: d.arn, name: d.name, parent: d.isCluster ? "cluster" : "" }));
    case "table": return list(tables(stage).map((t) => t.name), (n) => n);
    case "api": return [...new Map(apiStages(stage).map((a) => [a.id, { kind, id: a.id, name: a.name, parent: a.kind }])).values()];
    case "queue": return list(queues(stage).map((q) => q.name), (n) => queueUrl(stage, n));
    case "dashboard": return list(["Shop", "Warehouse"], (n) => n);
    case "logGroup": return list(logGroupNames.map(([n]) => n), (n) => n);
  }
  return [];
}

/** Routes for the views of the screenshots. */
export const routes = {
  machines: (stageId) => ({ stageId, view: "stateMachines" }),
  executions: (stageId) => ({ stageId, view: "executions", stateMachine: machine(stageId) }),
  execution: (stageId, step) => ({ stageId, view: "execution", execution: failedExecution(stageId), ...(step && { step }) }),
  data: (stageId, data) => ({ stageId, view: "execution", execution: failedExecution(stageId), data }),
  cluster: (stageId) => ({ stageId, view: "cluster", cluster: cluster(stageId) }),
  service: (stageId, name = "shop-api") => ({ stageId, view: "service", cluster: cluster(stageId), service: serviceArn(stageId, name) }),
  revisions: (stageId) => ({ stageId, view: "revisions", cluster: cluster(stageId), service: serviceArn(stageId, "shop-api"), deployed: ["shop-api:118", "shop-api:117"] }),
  taskDefinitions: (stageId) => ({ stageId, view: "taskDefinitions" }),
  taskDefinition: (stageId, family = "shop-api") => ({ stageId, view: "taskDefinition", family }),
  functions: (stageId) => ({ stageId, view: "functions" }),
  function: (stageId, name = "check-order") => ({ stageId, view: "function", function: functionArn(stageId, name) }),
  repositories: (stageId) => ({ stageId, view: "repositories" }),
  repository: (stageId, name = "tools/parcel-packer") => ({ stageId, view: "repository", repository: repository(stageId, name).arn }),
  instances: (stageId) => ({ stageId, view: "instances" }),
  instance: (stageId) => ({ stageId, view: "instance", instance: instances(stageId)[1].id, name: "build-runner-1" }),
  topics: (stageId) => ({ stageId, view: "topics" }),
  topic: (stageId, name = "order-events") => ({ stageId, view: "topic", topic: topicArn(stageId, name) }),
  tables: (stageId) => ({ stageId, view: "tables" }),
  table: (stageId, name = "orders") => ({ stageId, view: "table", table: name }),
  items: (stageId, name = "orders") => ({ stageId, view: "items", table: name }),
  databases: (stageId) => ({ stageId, view: "databases" }),
  database: (stageId, name = "inventory", kind = "db") => ({ stageId, view: "database", database: databaseArn(stageId, name, kind) }),
  caches: (stageId) => ({ stageId, view: "caches" }),
  cache: (stageId, name = "catalog", kind) => ({ stageId, view: "cache", cache: cacheArn(stageId, name, kind) }),
  apis: (stageId) => ({ stageId, view: "apis" }),
  api: (stageId, name = "shop-api") => ({ stageId, view: "api", api: hex(name, 10), kind: "REST", name, apiStage: "live" }),
  apiRequests: (stageId, name = "shop-api") => ({ stageId, view: "apiRequests", api: hex(name, 10), kind: "REST", name, apiStage: "live" }),
  queues: (stageId) => ({ stageId, view: "queues" }),
  queue: (stageId, name = "orders") => ({ stageId, view: "queue", queue: queueUrl(stageId, name) }),
  parameters: (stageId) => ({ stageId, view: "parameters" }),
  parameter: (stageId, name = "/orders/db/pool-size") => ({ stageId, view: "parameter", parameter: name }),
  parameterComparison: (stageId, other) => ({ stageId, view: "parameterComparison", folder: "/orders", other }),
  secrets: (stageId) => ({ stageId, view: "secrets" }),
  secret: (stageId, name = "billing/db") => ({ stageId, view: "secret", secret: secretArn(stageId, name) }),
  dashboard: (stageId) => ({ stageId, view: "dashboard", dashboard: "Shop" }),
  own: () => ({ stageId: "", view: "ownDashboard", dashboard: ownId }),
  logGroups: (stageId) => ({ stageId, view: "logGroups" }),
  logGroup: (stageId, group = "/ecs/shop-api") => ({ stageId, view: "logGroup", group }),
};

const range = { hours: 24, from: null, to: null };
const noFilter = { search: "" };

/** The answers by service and method, as the bindings name them. They get the arguments of the call. */
const answers = (scene) => ({
  "windows.Tabs": () => JSON.stringify(scene.window ?? {}),
  "settings.Get": () => {
    const { style = "macos", theme = "light" } = scene;
    return { settings: { language: "en", style: "system", theme, icon: "glass", restoreWindow: true, checkForUpdates: true, renewSignIns: false }, activeLanguage: "en", activeStyle: style, systemLanguage: "en", systemStyle: style };
  },
  "update.Version": () => "1.0.0",
  "update.Offer": () => null,
  "signin.List": () => stages.map((stage) => ({ stage, status: { state: "signedIn", step: "none", device: "", identity: `arn:aws:sts::${stage.accountId}:assumed-role/${stage.login.roleName}/jane`, expires: new Date(now + 7.4 * hour).toISOString(), error: "" } })),
  "signin.Accounts": () => stages.map(({ accountId: id, name }) => ({ id, name: `shop-${name.toLowerCase()}` })),
  "signin.Roles": () => ["Developer", "Operator", "ReadOnly"],
  "signin.Profiles": () => [{ name: "shop-dev", region, mfa: false }],
  "catalog.Favourites": () => [{ stageId: "prod", resource: resources("prod", "stateMachine")[3] }, { stageId: "prod", resource: resources("prod", "queue")[1] }],
  "catalog.Resources": resources,
  "catalog.Counterpart": (stage, r) => ({ found: true, resource: resources(stage, r.kind).find((o) => o.name === r.name) }),

  "stepfunctions.StateMachines": (stage) => machineNames.map((name) => ({ arn: machine(stage, name), name, created: ago((seedOf(name) % 300) * day) })),
  "stepfunctions.Filter": () => ({ statuses: [], hours: 24, from: null, to: null, tasks: "all", subs: "all", search: "" }),
  "stepfunctions.Executions": (stage, parent, status) => ({ executions: executions(stage, parent.split(":").at(-1)).filter((e) => !status || e.status === status), next: "" }),
  "stepfunctions.Tasks": (_, execution) => summary(execution),
  "stepfunctions.Execution": detail,
  "stepfunctions.ExecutionInput": () => JSON.stringify(input),
  "stepfunctions.StepData": (_, __, step) => ({ input: JSON.stringify(input), output: step === "Pack parcels" ? "" : JSON.stringify({ ...input, documents: ["delivery-note.pdf", "label.pdf"], stock: "reserved" }), error: step === "Pack parcels" ? "States.TaskFailed" : "", cause: "", run: 0, runs: 1 }),
  "stepfunctions.FindExecution": (stage, name) => executions(stage, "order-fulfillment").find((e) => e.name === name)?.arn ?? "",
  "stepfunctions.Events": () => [],
  "stepfunctions.Callers": (stage) => ({ callers: ["check-order", "notify-support"].map((name) => ({ function: functionArn(stage, name), stateMachine: machine(stage) })), complete: true }),
  "stepfunctions.Origins": (stage) => ({ [taskArn(stage, "pack-2")]: { execution: failedExecution(stage), step: "Pack parcels" } }),

  "ecs.Clusters": (stage) => [{ arn: cluster(stage), name: "shop", status: "ACTIVE", services: 4, running: ecsTasks(stage).tasks.length - 1, pending: 0 }, { arn: arn("ecs", stage, "cluster/tools"), name: "tools", status: "ACTIVE", services: 1, running: 1, pending: 0 }],
  "ecs.Cluster": (stage) => ({ info: { arn: cluster(stage), name: "shop", status: "ACTIVE", services: 4, running: ecsTasks(stage).tasks.length - 1, pending: 0 }, services: services(stage), tasks: ecsTasks(stage) }),
  "ecs.Filter": () => ({ states: [], ...noFilter }),
  "ecs.Details": (stage, _, id) => serviceDetail(stage, id),
  "ecs.Health": (stage) => ({ cpu: 41.6, memory: 63.2, minimum: 2, maximum: 12, healthy: stage === "prod" ? 6 : 2, unhealthy: 0, metricsError: "", scalingError: "", targetsError: "" }),
  "ecs.ServiceNames": (stage) => services(stage).map((s) => ({ arn: s.arn, name: s.name, cluster: cluster(stage) })),
  "ecs.Families": () => families,
  "ecs.Definition": (stage, name) => definitionOf(stage, name.split(":")[0]),
  "ecs.DefinitionJSON": (stage, name) => {
    const { family, revision, cpu, memory, networkMode, taskRole, executionRole, containers } = definitionOf(stage, name.split(":")[0]);
    return JSON.stringify({
      containerDefinitions: containers.map((c) => ({ cpu: 0, environment: [{ name: "CACHE_TTL", value: "300" }, { name: "LOG_LEVEL", value: "info" }], essential: c.essential, image: c.image, name: c.name, portMappings: c.ports.map((p) => ({ containerPort: parseInt(p), protocol: "tcp" })) })),
      cpu, executionRoleArn: executionRole, family, memory, networkMode, requiresCompatibilities: ["FARGATE"], revision, status: "ACTIVE", taskRoleArn: taskRole,
    });
  },
  "ecs.DefinitionUses": (stage) => services(stage).map((s) => ({ definition: s.definition, cluster: cluster(stage), service: s.arn, name: s.name, tasks: s.running })),
  "ecs.Revisions": (_, family) => Array.from({ length: 8 }, (_, i) => `${family}:${121 - i}`),
  "ecs.Revision": (_, name) => revision(name),
  "ecs.LogSources": (_, tasks) => tasks.map((t) => ({ task: t.arn, container: "parcel-packer", region, group: "/ecs/parcel-packer", stream: t.arn, problem: "" })),

  "logs.Groups": () => logGroupNames.map(([name, days]) => ({ name, days, bytes: seedOf(name) % 9_000_000_000 })),
  "logs.Streams": () => ({ streams: Array.from({ length: 5 }, (_, i) => ({ name: `ecs/shop-api/${hex(`api${i}`, 32)}`, last: ago(i * 3 * hour + minute) })), next: "" }),
  "logs.Latest": (_, stream) => page(stream.group === "/ecs/parcel-packer" ? packerLog(now - 96.4 * minute) : apiLog()),
  "logs.NewerThan": () => page([]),
  "logs.OlderThan": () => page([]),
  "logs.Problems": () => page(apiLog().filter((l) => /ERROR|WARN/.test(l.message))),
  "logs.Containers": () => [],

  "lambda.Functions": functions,
  "lambda.Filter": () => ({ traits: [], ...range, runtime: "", ...noFilter, invocations: "all" }),
  "lambda.Numbers": (_, ids) => Object.fromEntries(ids.map((id) => [id, lambdaNumbers(id)])),
  "lambda.Usage": () => ({ triggers: [{ service: "sqs", name: "orders", arn: "", disabled: false }], memory: 84, triggersError: "", memoryError: "" }),
  "lambda.Details": (stage, id) => ({ function: functions(stage).find((f) => id.endsWith(f.name)), state: "Active", update: "Successful", reason: "", deadLetter: "", aliases: [{ name: "live", version: "27" }], triggers: [{ service: "sqs", name: "orders", arn: arn("sqs", stage, "orders"), disabled: false }], aliasesError: "", triggersError: "" }),
  "lambda.Activity": (_, id) => ({ ...lambdaNumbers(id), median: 118, p95History: curve(`p95${id}`, 24, 260, 120), concurrent: 7 }),
  "lambda.ColdStarts": () => ({ count: 31, complete: true }),
  "lambda.Invocations": (stage) => ({ invocations: invocations(stage), before: null, missing: false }),
  "lambda.InvocationLog": (_, _group, i) => ({ lines: i.outcome === "timeout" ? timeoutLog(i) : apiLog().slice(0, 6), trimmed: false }),
  "lambda.FindInvocation": (stage, call) => ({ function: functions(stage)[0], invocation: call.failed ? { ...invocations(stage)[0], requestId: call.requestId, outcome: "timeout", started: call.started, ended: call.stopped } : invocations(stage)[0], candidates: 1, missing: false }),

  "ecr.Repositories": (stage) => repositoryNames.map((name) => repository(stage, name)),
  "ecr.Filter": () => ({ traits: [], ...noFilter, images: "all" }),
  "ecr.Overview": (_, repo) => ({ newest: image(repo.name, 0), count: 14 + (seedOf(repo.name) % 30), size: 1_900_000_000, scan: scan(repo.name), scanError: "" }),
  "ecr.Placements": (_, repo, ids) => placements(repo, ids),
  "ecr.Details": (stage, id) => ({ repository: repositoryAt(stage, id), images: Array.from({ length: 12 }, (_, i) => image(repositoryAt(stage, id).name, i)) }),
  "ecr.Scan": (stage, id) => scan(repositoryAt(stage, id).name),
  "ecr.Findings": () => ({ findings: findings.map(([id, severity, name, version, fixed]) => ({ id, severity, url: "", packages: [{ name, version, fixed }] })), more: false }),

  "ec2.Instances": (stage) => ({ instances: instances(stage), checksError: "" }),
  "ec2.Filter": () => ({ kinds: [], ...noFilter }),
  "ec2.CPU": (_, ids) => Object.fromEntries(ids.map((id) => [id, 4 + (seedOf(id) % 60)])),
  "ec2.Details": instanceDetail,
  "ec2.Activity": () => ({ cpu: { latest: 37.4, at: ago(3 * minute), history: curve("cpu", 36, 38, 40) }, memory: { latest: 58.1, at: ago(3 * minute), history: curve("memory", 36, 57, 10) }, memoryError: "" }),
  "ec2.Console": () => ({ text: ["Booting Linux on physical CPU 0x0", "systemd[1]: Reached target Network is Online", "cloud-init[1842]: Cloud-init finished", "Amazon Linux 2023", "build-runner-1 login:"].map((line, i) => `[${String(3 + i * 2.4).slice(0, 4).padStart(5)}] ${line}`).join("\n"), updated: ago(18 * day) }),

  "parameters.Parameters": (stage) => ({ parameters: parameters(stage), valuesError: "" }),
  "parameters.Filter": () => ({ kinds: [], ...noFilter, flat: false, open: ["/orders", "/orders/db", "/orders/payment"] }),
  "parameters.Details": (stage, name) => {
    const parameter = parameterAt(stage, name);
    return { parameter, arn: arn("ssm", stage, `parameter${name}`), description: "Connections of each task to the database", tier: "Standard", dataType: "text", kmsKey: parameter.secret ? "alias/aws/ssm" : "", tags: [{ key: "managed-by", value: "terraform" }, { key: "team", value: "orders" }], versions: versionsOf(parameter), valueError: "", tagsError: "", versionsError: "" };
  },
  "parameters.Uses": (stage, name) => {
    const use = (kind, name, variable, hours, rest = {}) => ({ kind, arn: kind === "function" ? functionArn(stage, name) : serviceArn(stage, name), name, cluster: kind === "function" ? "" : cluster(stage), variables: [variable], atStart: true, selector: "", tasks: hours.map((h) => ({ created: ago(h * hour), started: ago(h * hour - minute) })), ...rest });
    const known = name.endsWith("pool-size") ? [use("service", "shop-api", "DB_POOL_SIZE", [50, 50, 49, 49]), use("service", "shop-worker", "DB_POOL_SIZE", [2, 2]), use("function", "check-order", "POOL_PARAMETER", [], { atStart: false })] : [];
    return { uses: known, error: "" };
  },
  "parameters.Content": (stage, name) => {
    const { value, number, secret } = parameterAt(stage, name);
    return { text: value ?? "made-up-value", number, secret };
  },
  "parameters.Reveal": () => "made-up-value",
  "parameters.SameSecrets": (_, __, pairs) => Object.fromEntries(pairs.map(({ name }) => [name, false])),
  "secretsmanager.Secrets": (stage) => secrets(stage),
  "secretsmanager.Filter": () => ({ kinds: [], ...noFilter }),
  "secretsmanager.Details": (stage, id) => {
    const secret = secrets(stage).find((s) => s.arn === id);
    return { secret, tags: [{ key: "team", value: secret.name.split("/")[0] }], replicas: [], versions: secretVersions(secret), versionsError: "" };
  },
  "secretsmanager.Uses": (stage, name) => {
    const use = (kind, service, variable, days, rest = {}) => ({ kind, arn: kind === "function" ? functionArn(stage, service) : serviceArn(stage, service), name: service, cluster: kind === "function" ? "" : cluster(stage), variables: [variable], atStart: true, selector: "", tasks: days.map((d) => ({ created: ago(d * day), started: ago(d * day - minute) })), ...rest });
    return { uses: name === "billing/db" ? [use("service", "billing-api", "DB_PASSWORD", [2, 2, 2]), use("service", "billing-export", "DB_PASSWORD", [41]), use("function", "send-invoice", "DB_SECRET", [], { atStart: false })] : [], error: "" };
  },
  "secretsmanager.Reveal": () => ({ text: JSON.stringify({ username: "billing_app", password: "made-up", host: "billing.db.example.com", port: 5432 }), binary: false }),
  "sns.Topics": (stage) => ({ topics: topics(stage), subscriptionsError: "" }),
  "sns.Filter": () => ({ kinds: [], ...noFilter }),
  "sns.Numbers": (_, names) => Object.fromEntries(names.map((name) => [name, { published: published(name), failed: failedDeliveries(name) }])),
  "sns.Details": (stage, id) => topicDetails(stage, id),
  "sns.Activity": (_, name) => ({ published: published(name), failed: failedDeliveries(name), delivered: published(name).map((n) => Math.round(n * 2.2)), filtered: published(name).map((n) => Math.round(n * 2.7)), start: ago(3 * hour), step: 300 }),
  // The real answer comes from Go. This one knows as much as the picture needs.
  "sns.Recipients": (subscriptions, draft) => subscriptions.map(({ filterPolicy }) => {
    if (!filterPolicy) return { answer: "yes", reason: "", key: "" };
    const [[key, wanted]] = Object.entries(JSON.parse(filterPolicy));
    const value = draft.attributes.find((a) => a.name === key)?.value;
    if (value === undefined) return { answer: "no", reason: "missing", key };
    return wanted.includes(value) ? { answer: "yes", reason: "", key: "" } : { answer: "no", reason: "different", key };
  }),
  "elasticache.Caches": (stage) => ({ caches: caches(stage), clustersError: "", serverlessError: "" }),
  "elasticache.Filter": () => ({ kinds: [], ...noFilter }),
  "elasticache.Numbers": (_, asked) => asked.map(({ name }) => cacheNumbers(name)),
  "elasticache.Details": cacheDetails,
  "elasticache.Uses": (stage) => {
    const use = (kind, name, arn, variable) => ({ kind, arn, name, cluster: kind === "service" ? cluster(stage) : "", variables: [variable], atStart: false, selector: "", tasks: [] });
    return { uses: [use("service", "shop-api", serviceArn(stage, "shop-api"), "CACHE_URL"), use("service", "shop-web", serviceArn(stage, "shop-web"), "REDIS_HOST"), use("function", "sync-prices", functionArn(stage, "sync-prices"), "CACHE_HOST")], error: "" };
  },
  "elasticache.Activity": (_, { name, nodes }) => ({
    ...cacheNumbers(name), connections: curve(`${name}n`, 36, 340, 20), start: ago(3 * hour), step: 300,
    nodes: nodes.map(({ role }, i) => ({ memory: cacheLoad[name][0] - Math.floor(i / 2), cpu: role === "replica" ? 12 - i / 2 : 44 - i * 2, lag: role === "replica" ? 0.3 - i / 20 : null, role })),
  }),
  "rds.Databases": (stage) => ({ databases: databases(stage), clustersError: "", maintenanceError: "" }),
  "rds.Filter": () => ({ kinds: [], ...noFilter }),
  "rds.Numbers": (_, names) => names.map(databaseNumbers),
  "rds.Storage": (_, names) => names.map(storageOf),
  "rds.Details": databaseDetails,
  "rds.CreateSnapshot": () => null,
  "rds.Snapshots": () => [{ name: "inventory-20270101-1732", status: "creating", progress: 45, created: null, size: 200 }, { name: "before-migration", status: "available", progress: 100, created: ago(40 * day), size: 100 }],
  "rds.Uses": (stage) => {
    const use = (kind, name, arn, variables) => ({ kind, arn, name, cluster: kind === "service" ? cluster(stage) : "", variables, atStart: false, selector: "", tasks: [] });
    return { uses: [use("service", "shop-api", serviceArn(stage, "shop-api"), ["DB_HOST", "DB_PASSWORD"]), use("function", "check-order", functionArn(stage, "check-order"), ["DATABASE_URL"])], error: "" };
  },
  "rds.Activity": (_, name) => ({ ...databaseNumbers(name), highestCpu: 52, highestConnections: 97, start: ago(3 * hour), step: 300 }),
  "rds.Events": () => [[5, "Free storage is low: 11 GB are left"], [12, "Finished DB instance backup"], [101, "Multi-AZ instance failover completed"]].map(([h, message]) => ({ at: ago(h * hour), message, categories: [] })),
  "dynamodb.Tables": (stage) => ({ tables: tables(stage), consumersError: "" }),
  "dynamodb.Filter": () => ({ kinds: [], ...noFilter }),
  "dynamodb.Numbers": (_, asked) => asked.map(({ table }) => tableNumbers(table)),
  "dynamodb.Backups": (_, names) => Object.fromEntries(names.map((name) => [name, { enabled: !["feature-flags", "sessions"].includes(name), earliest: null, latest: null, error: "" }])),
  "dynamodb.Details": (stage, name) => tableDetails(stage, name),
  "dynamodb.RecentQueries": () => queries,
  "dynamodb.RememberQuery": () => queries,
  "dynamodb.Items": (stage) => ({ items: orderItems(stage), read: 42, units: 5.5, next: "" }),
  "dynamodb.ReadDraft": (text, typed, old) => {
    const before = JSON.parse(old);
    const type = (value) => (Array.isArray(value) ? { L: value.map(type) } : typeof value === "object" ? { M: Object.fromEntries(Object.entries(value).map(([k, v]) => [k, type(v)])) } : typeof value === "string" ? { S: value } : typeof value === "boolean" ? { BOOL: value } : { N: String(value) });
    const plain = (value) => { const [kind, v] = Object.entries(value)[0]; return kind === "N" ? Number(v) : kind === "L" ? v.map(plain) : kind === "M" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, plain(x)])) : v; };
    const content = JSON.parse(text);
    const item = typed ? content : Object.fromEntries(Object.entries(content).map(([k, v]) => [k, before[k] && JSON.stringify(plain(before[k])) === JSON.stringify(v) ? before[k] : type(v)]));
    const names = [...new Set([...Object.keys(before), ...Object.keys(item)])].filter((k) => JSON.stringify(before[k]) !== JSON.stringify(item[k]));
    return { item: JSON.stringify(item), changes: names.map((name) => ({ name, before: before[name] ? JSON.stringify(before[name]) : "", after: item[name] ? JSON.stringify(item[name]) : "" })) };
  },
  "dynamodb.Uses": (stage) => {
    const use = (kind, name, arn, variable) => ({ kind, arn, name, cluster: kind === "service" ? cluster(stage) : "", variables: [variable], atStart: false, selector: "", tasks: [] });
    return { uses: [use("service", "shop-api", serviceArn(stage, "shop-api"), "ORDERS_TABLE"), use("function", "check-order", functionArn(stage, "check-order"), "TABLE_NAME"), use("stateMachine", "order-fulfillment", machine(stage), "Save order")], error: "" };
  },
  "dynamodb.Activity": (_, { table }) => ({
    ...tableNumbers(table), start: ago(3 * hour), step: 300,
    parts: [{ index: "", reads: 1, writes: 1, readThrottles: null, writeThrottles: null }, ...(table === "orders" ? [{ index: "by-customer", reads: 1, writes: 1, readThrottles: 0, writeThrottles: 38 }, { index: "by-status", reads: 1, writes: 1, readThrottles: 0, writeThrottles: 0 }] : [])],
  }),
  "apigateway.Stages": (stage) => ({ stages: apiStages(stage), addressesError: "" }),
  "apigateway.Filter": () => ({ kinds: [], ...noFilter, hours: 3, from: null, to: null, requests: "failed" }),
  "apigateway.Numbers": (_, stages) => stages.map((s) => apiNumbers(s.name, s.stage)),
  "apigateway.Details": (stage, _, id) => apiDetails(stage, id),
  "apigateway.Activity": (_, s) => ({ ...apiNumbers(s.name, s.stage), p95History: Array.from({ length: 36 }, (_, i) => (i < 24 ? 230 + (i % 5) * 8 : 240 + (i - 23) * 215)), start: ago(3 * hour), step: 300 }),
  "apigateway.RouteNumbers": (_, s, routes) => routes.map(({ method, path }) => { const [, , calls, serverErrors, p95] = apiRoutes.find(([m, p]) => m === method && p === path); return { calls, serverErrors, p95 }; }),
  "apigateway.Deployments": () => [{ id: "d1", description: "Checkout v2", created: ago(3 * day) }, { id: "d0", description: "Carts", created: ago(14 * day) }, { id: "c9", description: "", created: ago(40 * day) }],
  "apigateway.RouteChanges": () => ({ known: true, added: [], removed: [{ method: "POST", path: "/checkout" }, { method: "GET", path: "/checkout/{id}" }], changed: [{ method: "GET", path: "/orders/{id}" }] }),
  "apigateway.Requests": () => ({ requests: apiRequests(), before: null, unreadable: 0, missing: false }),
  "sqs.Queues": (stage) => ({ queues: queues(stage), consumersError: "" }),
  "sqs.Filter": () => ({ kinds: [], ...noFilter }),
  "sqs.Names": (stage) => queues(stage).map(({ url, name }) => ({ url, name })),
  "sqs.Numbers": (_, names) => Object.fromEntries(names.map((name) => [name, { age: queueAge[name] ?? null, ready: curve(name, 24, queueAge[name] ? 60 : 0, queueAge[name] ? 70 : 0) }])),
  "sqs.Details": (stage, url) => {
    const queue = queueAt(stage, url);
    return { queue, deadLetter: queue.deadLetter && queueAt(stage, queue.deadLetter.url), sources: queue.sources.map((s) => queueAt(stage, s.url)), move: null, deadLetterError: "", sourcesError: "", consumersError: "", moveError: "" };
  },
  "sqs.Activity": () => ({ age: 96, ready: curve("ready", 36, 130, 110), ages: curve("ages", 36, 70, 60), sent: curve("sent", 36, 240, 120), deleted: curve("deleted", 36, 230, 120), deadLetters: curve("dead", 36, 5, 3).map(Math.round), start: ago(3 * hour), step: 300 }),
  "sqs.Receive": () => ({ messages, until: new Date(now + 5 * minute).toISOString() }),

  "dashboards.List": () => [{ name: "Shop", modified: ago(9 * day) }, { name: "Warehouse", modified: ago(41 * day) }],
  "dashboards.Dashboard": (stage, name) => ({ name, widgets: shopDashboard(stage), variables: false }),
  "dashboards.Range": () => range,
  "dashboards.Own": own,
  "dashboards.Alarms": (stage, arns) => alarms(stage).filter((a) => arns.includes(a.arn)),
  "dashboards.AllAlarms": alarms,
  "dashboards.Numbers": (stage, w, r) => {
    const series = w.metrics.map((m) => {
      const [base, spread] = m.namespace.split("|").map(Number);
      const all = points(stage + m.label, r, base, spread, w.whole ? 1 : 48);
      return { all, series: { label: m.label, color: "", right: false, step: all.step, points: all.points, note: "" } };
    });
    return { start: series[0]?.all.start ?? now - day, end: now, series: series.map((s) => s.series), lines: w.lines };
  },
  "dashboards.Query": () => ({ fields: ["@timestamp", "path", "ms"], rows: [["/checkout", 912], ["/products", 744], ["/checkout", 701], ["/orders/20418", 655], ["/cart", 590]].map(([path, ms], i) => [ago((i * 83 + 12) * minute).replace("T", " ").replace("Z", ""), path, String(ms)]), scanned: 48_000_000 }),
  "dashboards.Trend": trend,
});

/** Answers a call. Those that only save something have no answer. */
export function answer(scene, name, args) {
  const answered = answers(scene)[name];
  if (answered) return { value: answered(...args) ?? null };
  return { value: null, unknown: !/\.(Save\w*|Shows|CloseSettings|ChooseContainer|Release)$/.test(name) };
}
