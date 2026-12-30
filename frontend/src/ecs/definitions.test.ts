import { expect, test } from "vitest";
import { usersOf } from "./definitions";

const use = (definition: string, name: string, tasks: number, service = `arn:${name}`) => ({ definition, cluster: "arn:cluster/main", service, name, tasks });

test("groups what uses a task definition by service", () => {
  const uses = [use("api:9", "api", 1), use("api:10", "api", 2), use("api-old:3", "api", 1), use("api:9", "copy", 0), use("api:8", "api", 1, "")];
  expect(usersOf("api", uses)).toEqual([
    { cluster: "arn:cluster/main", service: "arn:api", name: "api", tasks: 3, revisions: [{ definition: "api:10", tasks: 2 }, { definition: "api:9", tasks: 1 }] },
    { cluster: "arn:cluster/main", service: "arn:copy", name: "copy", tasks: 0, revisions: [{ definition: "api:9", tasks: 0 }] },
    { cluster: "arn:cluster/main", service: "", name: "api", tasks: 1, revisions: [{ definition: "api:8", tasks: 1 }] },
  ]);
  expect(usersOf("none", uses)).toEqual([]);
});
