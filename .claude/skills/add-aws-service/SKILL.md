---
name: add-aws-service
description: Add support for another AWS service (for example EC2, Lambda or CloudWatch metrics) or a new resource view to cloudCommander. Use when a new service, resource list, detail view or AWS action is requested.
---

# Add an AWS service

Look at how Step Functions and ECS are built first and follow the same structure.

1. **Clarify the scope.** Which lists, details and actions are needed? Which links to existing services matter
   (for example "started by")? Ask if this is not clear from the request.
2. **Check the API.** Read the AWS SDK for Go v2 documentation for the calls involved. Note pagination, rate limits,
   how long data stays available, and which filters the server supports. Filters it lacks are applied in the app,
   and the UI must not suggest complete results while pages are still missing.
3. **Go side, test first.** Declare a small interface with only the SDK methods used, write tests against a fake,
   then implement. Cover pagination, throttling, missing permissions and an expired login.
4. **Views.** Reuse the shared table, filter bar, detail panel and log panel. Persist filters per resource and stage,
   and make the view restorable after a restart.
5. **Actions that change AWS** need the shared confirmation dialog naming stage, account and resource.
6. **Texts** in German and English.
7. **IAM.** Add the new permissions to the list in the README, separated into reading and changing.
8. **Verify** in both styles, light and dark, then run `/code-review`.
