# cloudCommander

Desktop app for macOS, Linux and Windows that gives quick access to AWS resources: Step Functions, ECS, Lambda, ECR,
EC2, DynamoDB, RDS, ElastiCache, API Gateway, SNS, SQS, Parameter Store, Secrets Manager, CloudWatch dashboards and CloudWatch Logs. You can sign in to several AWS accounts at once and look at two
stages, such as DEV and PROD, side by side. It is in early development.

Installed versions update themselves from the GitHub releases, after asking you.

The roadmap is in [docs/PLAN.md](docs/PLAN.md) (German).

## Contents

- [Features](#features)
  - [Stages side by side](#stages-side-by-side)
  - [Step Functions](#step-functions)
  - [ECS](#ecs)
  - [Lambda](#lambda)
  - [ECR](#ecr)
  - [EC2](#ec2)
  - [DynamoDB](#dynamodb)
  - [RDS](#rds)
  - [ElastiCache](#elasticache)
  - [API Gateway](#api-gateway)
  - [SNS](#sns)
  - [SQS](#sqs)
  - [Parameter Store](#parameter-store)
  - [Secrets Manager](#secrets-manager)
  - [Dashboards](#dashboards)
  - [CloudWatch Logs](#cloudwatch-logs)
  - [Search and favourites](#search-and-favourites)
  - [Protection against changes](#protection-against-changes)
  - [Accounts and sign-in](#accounts-and-sign-in)
  - [Appearance](#appearance)
- [Keyboard shortcuts](#keyboard-shortcuts)
- [Permissions](#permissions)
- [Development](#development)
- [License](#license)

## Features

All data in the screenshots is made up.

### Stages side by side

A stage is an account and a region with a name and a color, which every view shows. A tab can be split into up to four
views, each with a stage of its own. Click an entry of a list and its details open next to it, then follow what you
select. "Compare with PROD" opens the same resource of the other stage.

The button with the cloud opens the page of a resource in the AWS console. The browser signs in
to the account of the stage by itself, with the same role or user: through the access portal of IAM Identity Center, or
with a link that AWS makes for it. Such a link is valid for 15 minutes, and the console for an hour at most. Whoever gets
the link in that time can sign in too, and it stays in the history of the browser. To have several accounts open at
once, turn on multi-session support in the AWS console.

Tabs can move to windows of their own, and windows, tabs and filters are back after a restart. A tab with a snowflake is
frozen: you can look at other entries in it, but it returns to its views when you leave it, and cannot be closed.

![Executions of the same state machine in DEV and PROD, side by side in a frozen tab](screenshots/side-by-side.png)

### Step Functions

The list of executions shows at a glance which of them started ECS tasks or other executions, how many, and in which
step. Filter by status, period, tasks and sub-executions, or search names and inputs. The preview below the list leads
to the failed step.

![List of executions with the ECS tasks they started, and a preview of a failed one](screenshots/executions.png)

An execution shows its flow as a graph, a timeline or a list of events. The logs of the ECS tasks and Lambda functions of
a step are one click away. You can start, stop and redrive executions.

![Flow of a failed execution with the log of the ECS task that failed](screenshots/execution.png)

The input and output of every step can be searched, and compared with those of another execution.

![Input of a step as JSON](screenshots/execution-data.png)

### ECS

A cluster lists its services and tasks, and tells which execution started a task. A service shows its tasks, CPU and
memory, deployments, events and the health of its targets. You can scale and redeploy it, and stop tasks.

![Cluster with its services, and next to it the details of a service](screenshots/ecs-service.png)

ECS also has a list of all task definitions, with what uses them. The details show the containers with their images, the
roles and all active revisions. Every revision can also be shown and copied as JSON.

![List of task definitions, and next to it the containers and revisions of one](screenshots/ecs-definitions.png)

Compare two revisions of a task definition to see what a deployment has changed.

![Differences between two revisions of a task definition](screenshots/ecs-revisions.png)

### Lambda

The list shows invocations, errors, duration and triggers, and marks outdated runtimes. A function lists its
invocations with their logs, cold starts, and the execution they belong to. You can invoke it with an event of your own.

![List of Lambda functions, and next to it the invocations and configuration of one](screenshots/lambda.png)

### ECR

See which version of an image runs in which stage, how far a stage is behind, and which vulnerabilities the scan of ECR
has found. Images can be deleted, but not while they are in use.

![Repositories with the versions in DEV and PROD, and the vulnerabilities of an image](screenshots/ecr.png)

### EC2

Instances with their status checks, CPU and memory, configuration, volumes and system log. You can start, stop and
reboot them.

![List of EC2 instances, and next to it the details of one](screenshots/ec2.png)

### DynamoDB

Tables with their capacity, size and usage, and how often AWS has throttled them in the last three hours. The list shows
which Lambda functions read a stream, and you can filter for tables that cannot be restored to an earlier point in time.
The details tell whether the table itself or one of its indexes was throttled, since an index at its limit also stops
writes to the table.

![List of tables, and next to it the usage and the indexes of one](screenshots/dynamodb.png)

They also show what uses a table: the ECS services and Lambda functions that have its name in an environment variable, and
the steps of state machines that work with it.

You can query the items of a table or of one of its indexes, or scan all of them. The app only reads when you press the
button, page by page, and tells how many items AWS has read and how many read units that took. An item shows the type of each
value. ARNs and queue URLs in it are links to the execution, queue or function they name. Numbers keep all their digits, also
when you save the items as JSON. The app remembers your last five queries for each table, with the values in them, in its
settings folder.

You can create, change and delete items. Before a change, the app shows the old and the new value of each attribute, and which
Lambda functions get to know of it through the stream. DynamoDB refuses the change if somebody has changed the item since you
read it.

![Query of the failed orders of a customer, and next to it one of the items](screenshots/dynamodb-items.png)

![Change of an item with the old and the new values](screenshots/dynamodb-change.png)

### RDS

Databases and Aurora clusters with their status, CPU load, connections, free storage and maintenance. The instances of a
cluster stand below it. Databases whose storage runs low stand out: less than 10 % is free, or it will be full within a week if
it goes on like in the last 14 days. Those that RDS can still enlarge by itself do not count. For a stopped database, the list
tells when AWS starts it again.

The details show how the free storage has changed, the events of the last 14 days, endpoints, backups and maintenance. They
also tell which changes wait for a restart, and lead to the secret with the credentials and to the logs in CloudWatch. The app
does not connect to a database and does not show what is in it.

You can create a snapshot, see how far it is, and restart an instance, with a failover to the other zone for Multi-AZ. Before a restart, the app
tells how many connections will end and what uses the database.

You also see what uses a database: the ECS services and Lambda functions that have its endpoint in an environment variable,
also inside of an address, or that get the password from the secret that RDS manages.

![List of databases, and next to it one whose storage is almost full](screenshots/rds.png)

![Restart of a database with the connections and programs it affects](screenshots/rds-restart.png)

### ElastiCache

Caches with Valkey, Redis OSS and Memcached, on nodes of their own or serverless, with their memory, hit rate and evictions of
the last three hours. Caches that are full stand out: they delete entries to make room, or at least 90 % of their memory are
used. You can also filter for those without a replica.

The details tell since when a cache has deleted entries and what the hit rate was before. They show each node with its role,
memory, CPU load and lag, and what the cache does when its memory is full. The app does not connect to a cache and does not show
what is in it.

You can test the failover of a shard. Before that, the app names the primary, the replica that takes over and how far it is
behind.

The details also list the ECS services and Lambda functions that have an endpoint of the cache in an environment variable, also inside
of an address.

![List of caches, and next to it a full one with its hit rate and nodes](screenshots/elasticache.png)

![Test of a failover with the nodes that change their roles](screenshots/elasticache-failover.png)

### API Gateway

REST, HTTP and WebSocket APIs with their stages, addresses, calls, errors and latency of the last three hours. The
details show since when calls have failed, and the routes that fail most come first, each with the Lambda function, state
machine or queue that answers it. From there it is one click to that function. They also tell how callers sign in, which
deployment is live and where the access log is.

API Gateway has stages of its own. The app calls them API stages, to tell them from yours such as DEV and PROD.

![List of APIs, and next to it the errors and routes of one](screenshots/api-gateway.png)

If a stage writes an access log as JSON, the app lists its calls. You can look for failed, rejected and slow ones, and
for a route, a caller or an ID. For each call, you see how long API Gateway and the function took, and next to it what
the Lambda function has logged for exactly this call.

You can roll a stage back to an earlier deployment. Before you do, the app tells which routes will be gone.

![Failed calls of an API, and next to them the log of the function that has answered one](screenshots/api-calls.png)

### SNS

Topics with who receives their messages, how much was published in the last three hours, and how many deliveries have
failed. You see subscriptions that nobody has confirmed, and topics that nobody listens to. The details show the filters
of the subscriptions and their dead-letter queues. If deliveries fail, a dead-letter queue with messages tells which
subscription is the likely cause.

![List of topics, and next to it the deliveries and subscriptions of one](screenshots/sns.png)

You can send a message. Before you do, the app tells which subscriptions will get it according to their filters, and why
the others will not.

![Dialog to send a message, with those who will get it](screenshots/sns-send.png)

### SQS

Queues with their waiting messages, the age of the oldest one, and what is in the dead-letter queue (DLQ). You can
receive, send and delete messages, purge a queue, and move messages back from the DLQ.

![List of queues, and next to it the throughput and configuration of one](screenshots/sqs.png)

### Parameter Store

Parameters in folders or as a flat list, with their values, which the search finds too. The details show the earlier
versions, and which ECS services and Lambda functions use the parameter. If tasks still run with an old value, you see
it and can redeploy their service. You can change the value, restore an earlier version and delete the parameter. Secret values stay hidden until you ask for one, and hide again after a minute.
The context menu shows a value in a window, with JSON in a readable form.

![Folders with parameters, and next to them the value of one and what uses it](screenshots/parameters.png)

Compare a folder with the same one of another stage to see what differs and what is missing. If the names contain the
stage, such as `/dev/orders` and `/prod/orders`, enter its name in the settings of both stages. Secret values can be
compared without showing them.

![Parameters of DEV and PROD in one table, with those that differ or are missing](screenshots/parameter-comparison.png)

### Secrets Manager

Secrets with their rotation and when somebody has read them last, so overdue rotations and forgotten secrets stand out.
The details show the versions, and whether a rotation has stopped halfway. A value stays hidden until you ask for it, and
hides again after a minute. Passwords and other fields that may be confidential are uncovered one by one.
The context menu shows the whole content in a window, with JSON in a readable form.

You also see which ECS services and Lambda functions use the secret, and which tasks still run with an old value. If a
rotation is overdue or has stopped, one click takes you to the log of the function that rotates.

You can change the value, start a rotation, and mark a secret for deletion or take that back. When you change single
fields, the others stay hidden and as they are.

![List of secrets, and next to it the uncovered fields of one and what uses it](screenshots/secrets.png)

### Dashboards

The app shows the dashboards of CloudWatch with their charts, numbers, alarms and Logs Insights queries. Those of two
stages next to each other always show the same period.

![CloudWatch dashboard with numbers, alarms and charts](screenshots/dashboard.png)

You can also put together dashboards of your own, whose tiles cover several stages. They are stored on your computer
only.

![Own dashboard with tiles for DEV and PROD](screenshots/own-dashboard.png)

### CloudWatch Logs

Browse all log groups and streams, or follow the logs of ECS tasks live. Errors and warnings are marked, and you can jump
from one to the next. Entries with JSON open formatted, and a whole log can be saved to a file.

![Log groups, and next to them the streams and the live log of one](screenshots/logs.png)

### Search and favourites

The search finds open tabs and resources of all stages, and executions by their ID. Mark what you often need with a star,
and it stays at the top of the sidebar.

![Search for a word in the resources of all stages](screenshots/search.png)

### Protection against changes

Every change needs a confirmation that names the stage, the account and the resource. For each stage, you choose between
read-only, confirming, and confirming by typing the name of the resource, which is the default.

![Question before a service in PROD is scaled, which asks for its name](screenshots/confirm.png)

### Accounts and sign-in

A stage signs in with IAM Identity Center, a profile of `~/.aws/config`, a role with or without MFA, or an access key.
Access keys and tokens are kept in the keychain of the system only.

![Window that adds a stage](screenshots/add-stage.png)

The settings show how long each sign-in is still valid, and let you change the color, region and protection of a stage.

![Settings of the accounts and stages](screenshots/settings.png)

### Appearance

The app follows the light or dark theme of the system. It looks like a macOS app on macOS and has a classic style on
Windows and Linux. You can change both, and the language (English or German), in the settings.

![Dark theme in the macOS style](screenshots/dark.png)

![Classic style of Windows and Linux](screenshots/classic.png)

## Keyboard shortcuts

| Action | macOS | Windows, Linux |
|---|---|---|
| **App and windows** | | |
| Settings | ⌘, | Ctrl+, ¹ |
| New window | ⌘N | Ctrl+N |
| Minimize window | ⌘M | Ctrl+M |
| Full screen on or off | ⌃⌘F | F11 |
| Hide the app | ⌘H | – |
| Hide other apps | ⌥⌘H | – |
| Quit | ⌘Q | Ctrl+Q or Alt+F4 ² |
| **Tabs and views** | | |
| New tab | ⌘T | Ctrl+T |
| Close tab | ⌘W | Ctrl+W |
| Next tab | ⌃Tab | Ctrl+Tab |
| Previous tab | ⌃⇧Tab | Ctrl+Shift+Tab |
| Show all tabs | ⇧⌘T | Ctrl+Shift+T |
| Open in a new tab, even if another tab shows it already | ⌘ and click | Ctrl and click |
| Back | ⌥← | Alt+← |
| Forward | ⌥→ | Alt+→ |
| Split right | ⌘D | Ctrl+D |
| Split down | ⇧⌘D | Ctrl+Shift+D |
| Show or hide the sidebar | ⌃⌘S | Ctrl+Shift+S |
| Zoom in | ⌘+ | Ctrl++ ¹ |
| Zoom out | ⌘- | Ctrl+- ¹ |
| Actual size | ⌘0 | Ctrl+0 |
| **Search** | | |
| Search resources | ⌘F | Ctrl+F |
| Choose a result, also in the list of all tabs | ↑ ↓ | ↑ ↓ |
| Open the chosen result or tab | Return | Enter |
| Open the chosen result in a new window | ⌘Return | Ctrl+Enter |
| Next match in the data of an execution or a comparison of revisions, from its search field | Return | Enter |
| **Lists and logs** | | |
| Previous or next entry, after a click into the list | ↑ ↓ | ↑ ↓ |
| Previous or next log entry while one is shown as JSON | ↑ ↓ | ↑ ↓ |
| Next error or warning in a log | ⌘G | F8 |
| Previous error or warning in a log | ⇧⌘G | Shift+F8 |
| Save log | ⌘S | Ctrl+S |
| **Editing** | | |
| Undo | ⌘Z | Ctrl+Z |
| Redo | ⇧⌘Z | Ctrl+Shift+Z |
| Cut | ⌘X | Ctrl+X |
| Copy | ⌘C | Ctrl+C |
| Paste | ⌘V | Ctrl+V |
| Select all | ⌘A | Ctrl+A |
| **With the focus on it** | | |
| Change the width of the sidebar, at its edge | ← → | ← → |
| Change the size of split views, at the line between them | ← → or ↑ ↓ | ← → or ↑ ↓ |
| Move a tile while editing your own dashboard, at its handle | ← → ↑ ↓ | ← → ↑ ↓ |
| Keep or discard the new name of a tab | Return or Esc | Enter or Esc |
| **Close or cancel** | | |
| Close a dialog, the preview of an input, the settings, or the window for a new stage or an update | Esc | Esc |
| Cancel dragging a tab, view or sidebar entry | Esc | Esc |

¹ Not on Windows: Wails 3.2.0 does not recognize these keys there. Use the menu instead.

² Many Linux desktops take Alt+F4 for themselves and only close the window in front. The app quits with its last window.

## Permissions

The app needs these IAM permissions to read:

| Service | Actions |
|---|---|
| Step Functions | `states:ListStateMachines`, `states:DescribeStateMachine`, `states:ListExecutions`, `states:DescribeExecution`, `states:DescribeStateMachineForExecution`, `states:GetExecutionHistory`, `states:DescribeMapRun` |
| ECS | `ecs:ListClusters`, `ecs:DescribeClusters`, `ecs:ListServices`, `ecs:DescribeServices`, `ecs:ListTasks`, `ecs:DescribeTasks`, `ecs:DescribeTaskDefinition`, `ecs:ListTaskDefinitionFamilies`, `ecs:ListTaskDefinitions`, `ecs:ListServiceDeployments`, `ecs:DescribeServiceRevisions` |
| Lambda | `lambda:ListFunctions`, `lambda:GetFunctionConfiguration`, `lambda:ListAliases`, `lambda:ListEventSourceMappings`, `lambda:GetPolicy`, `logs:FilterLogEvents`, `cloudwatch:GetMetricData` |
| ECR | `ecr:DescribeRepositories`, `ecr:DescribeImages`, `ecr:DescribeImageScanFindings` |
| EC2 | `ec2:DescribeInstances`, `ec2:DescribeInstanceStatus`, `ec2:DescribeInstanceTypes`, `ec2:DescribeVolumes`, `ec2:DescribeImages`, `ec2:GetConsoleOutput`, `cloudwatch:GetMetricData`, `cloudwatch:ListMetrics` |
| DynamoDB | `dynamodb:ListTables`, `dynamodb:DescribeTable`, `dynamodb:DescribeContinuousBackups`, `dynamodb:DescribeTimeToLive`, `lambda:ListEventSourceMappings`, `cloudwatch:GetMetricData`, and `dynamodb:Query`, `dynamodb:Scan`, `dynamodb:GetItem` for the items, and to change them `dynamodb:PutItem`, `dynamodb:UpdateItem` and `dynamodb:DeleteItem` |
| RDS | `rds:DescribeDBInstances`, `rds:DescribeDBClusters`, `rds:DescribePendingMaintenanceActions`, `rds:DescribeEvents`, `rds:DescribeDBSnapshots`, `rds:DescribeDBClusterSnapshots`, `cloudwatch:GetMetricData`, and to change something `rds:CreateDBSnapshot`, `rds:CreateDBClusterSnapshot` and `rds:RebootDBInstance` |
| ElastiCache | `elasticache:DescribeReplicationGroups`, `elasticache:DescribeCacheClusters`, `elasticache:DescribeServerlessCaches`, `elasticache:DescribeCacheParameters`, `cloudwatch:GetMetricData`, and `elasticache:TestFailover` to test a failover |
| API Gateway | `apigateway:GET`, `cloudwatch:GetMetricData`, and `logs:FilterLogEvents`, `lambda:GetFunctionConfiguration`, `logs:GetLogEvents` for the calls and the logs of their functions |
| SNS | `sns:ListTopics`, `sns:ListSubscriptions`, `sns:GetTopicAttributes`, `sns:ListSubscriptionsByTopic`, `sns:GetSubscriptionAttributes`, `cloudwatch:GetMetricData`, `cloudwatch:DescribeAlarms`, and `sqs:GetQueueUrl`, `sqs:GetQueueAttributes` for dead-letter queues |
| SQS | `sqs:ListQueues`, `sqs:GetQueueAttributes`, `sqs:ListDeadLetterSourceQueues`, `sqs:ListMessageMoveTasks`, `lambda:ListEventSourceMappings`, `cloudwatch:GetMetricData` |
| Parameter Store | `ssm:DescribeParameters`, `ssm:GetParameters`, `ssm:GetParameterHistory`, `ssm:ListTagsForResource`, and `ssm:GetParameter` to show a secret value, or any value in a window |
| Secrets Manager | `secretsmanager:ListSecrets`, `secretsmanager:DescribeSecret`, `secretsmanager:ListSecretVersionIds`, `secretsmanager:GetSecretValue` to show a value or change single fields, and to change something `secretsmanager:PutSecretValue`, `secretsmanager:RotateSecret`, `secretsmanager:DeleteSecret` and `secretsmanager:RestoreSecret` |
| Dashboards | `cloudwatch:ListDashboards`, `cloudwatch:GetDashboard`, `cloudwatch:GetMetricData`, `cloudwatch:DescribeAlarms`, `logs:StartQuery`, `logs:GetQueryResults`, `logs:StopQuery`, `logs:FilterLogEvents` |
| CloudWatch Logs | `logs:GetLogEvents`, `logs:DescribeLogGroups`, `logs:DescribeLogStreams` |
| Numbers of a service | `cloudwatch:GetMetricData`, `application-autoscaling:DescribeScalableTargets`, `elasticloadbalancing:DescribeTargetHealth` |

Without `logs:DescribeLogGroups` and `logs:DescribeLogStreams`, only the list of log groups is missing. Without the last row, and without `ecs:ListServiceDeployments`, `ecs:DescribeServiceRevisions` and
`ecs:ListTaskDefinitions`, only these parts are missing in the view of a service.
Without `ecs:ListTaskDefinitionFamilies`, only the list of task definitions is missing, also in the search.
Without `lambda:ListAliases`, `lambda:ListEventSourceMappings` and `lambda:GetPolicy`, a function has no aliases or triggers, and without `logs:FilterLogEvents` no invocations.
Without `ecr:DescribeImageScanFindings`, only the vulnerabilities of images are missing.
Of the permissions for EC2, only `ec2:DescribeInstances` is needed to list the instances. Without the others, only these parts are missing.
Of the permissions for DynamoDB, only `dynamodb:ListTables` and `dynamodb:DescribeTable` are needed. Without the others, only these parts are missing. To query an index, the permissions must cover it as well, such as `arn:aws:dynamodb:eu-central-1:111122223333:table/orders/index/*`. If a table is encrypted with your own KMS key, reading items also needs `kms:Decrypt` for that key. To tell what uses a table, the app needs the permissions to read ECS, `lambda:ListFunctions`, `states:ListStateMachines` and `states:DescribeStateMachine`.
Of the permissions for RDS, only `rds:DescribeDBInstances` is needed. Without `rds:DescribeDBClusters`, the instances of a cluster stand on their own. Without the others, only these parts are missing. To tell what uses a database, the app needs the permissions to read ECS and `lambda:ListFunctions`. Of an environment variable with an address, it only keeps the host in memory, not the password.
Of the permissions for ElastiCache, only `elasticache:DescribeReplicationGroups` is needed. Without the others, only these parts are missing, such as Memcached and the versions without `elasticache:DescribeCacheClusters`. To tell what uses a cache, the app needs the permissions to read ECS and `lambda:ListFunctions`. Of an environment variable with an address, it only keeps the host in memory, not the password.
For API Gateway, `apigateway:GET` covers all APIs, stages, routes and custom domains. You can limit it to resources such as `arn:aws:apigateway:eu-central-1::/restapis*`, `/apis*` and `/domainnames*`. Without the last one, only the custom domains are missing. AWS allows only 10 of these calls a second for the whole account, so the app spreads them out. Numbers for each route need detailed metrics, which you turn on for a stage in API Gateway and AWS charges for. The calls need an access log in CloudWatch whose format is a JSON object with `$context.status`. To find the log of a function for certain, it also needs `$context.integration.requestId`. Without that, the app compares the times and only shows a log if there is no other at that time.
Of the permissions for SNS, only `sns:ListTopics` is needed for the list and `sns:GetTopicAttributes` for the details. Without the others, only these parts are missing. AWS allows only 30 of some of these calls a second for the whole account, so the app spreads them out and reads the first 100 subscriptions of a topic.
Of the permissions for SQS, only `sqs:ListQueues` and `sqs:GetQueueAttributes` are needed to list the queues. Without the others, only these parts are missing.
Of the permissions for the Parameter Store, only `ssm:DescribeParameters` is needed to list the parameters. Without the others, only these parts are missing. To tell what uses a parameter or a secret, the app needs the permissions to read ECS and `lambda:ListFunctions`. Task definitions and functions come with their environment variables. For this, the app only keeps those that look like the name of a parameter, or are the name or the ARN of a secret, in memory and not on disk. To show or compare secret values that are encrypted with your own KMS key, `kms:Decrypt` for that key is needed too.
Of the permissions for the Secrets Manager, `secretsmanager:ListSecrets` is needed for the list and `secretsmanager:DescribeSecret` for the details. Without `secretsmanager:ListSecretVersionIds`, only the dates of the versions are missing. To open the log of a rotation, the app needs `lambda:GetFunctionConfiguration`. To show a value that is encrypted with your own KMS key, `kms:Decrypt` for that key is needed too, and to change it `kms:GenerateDataKey`. To start a rotation, you also need `lambda:InvokeFunction` for the function that rotates.
Your own dashboards only need the permissions for what their tiles show. AWS charges for the numbers of CloudWatch that dashboards ask for, and for the data that a query of Logs Insights scans. The app asks for numbers every 5 minutes while you look at them, and runs a query when you open its dashboard or change the period, once it is on the screen, and again when you click on its button.
To tell which stage runs an image, the app also needs `lambda:GetFunction` for functions made of a container image, and the permissions for ECS. The answer to `lambda:GetFunction` includes the environment variables of a function. The app does not use or store them.

Actions that change something always ask first, and a stage can be set to read-only. They need these permissions:

| Service | Actions |
|---|---|
| Step Functions, start, stop and redrive an execution | `states:StartExecution`, `states:StopExecution`, `states:RedriveExecution` |
| ECS, stop a task | `ecs:StopTask` |
| ECS, scale and redeploy a service | `ecs:UpdateService`. AWS may also ask for `iam:PassRole` for the roles of the task definition |
| Lambda, invoke a function | `lambda:InvokeFunction` |
| ECR, delete an image | `ecr:BatchDeleteImage`. The app only deletes after it has read what runs in all stages that are signed in, so it needs the permissions for that as well |
| EC2, start, stop and reboot an instance | `ec2:StartInstances`, `ec2:StopInstances`, `ec2:RebootInstances` |
| Open the AWS console, for a stage that signs in with the access key of a user and without a role | `sts:GetFederationToken`. Without it, the page opens in an account that the browser is signed in to |
| API Gateway, choose another deployment | `apigateway:PATCH` for the stage, such as `arn:aws:apigateway:eu-central-1::/restapis/*/stages/*` or `/apis/*/stages/*` |
| SNS, send messages | `sns:Publish`, and for a topic with your own KMS key `kms:GenerateDataKey` and `kms:Decrypt` for that key |
| SQS, look at messages | `sqs:ReceiveMessage`, `sqs:ChangeMessageVisibility`. SQS counts this as an attempt to process a message. A stage that is read-only does not allow it. The button is the confirmation, there is no dialog |
| SQS, send and delete messages, purge a queue | `sqs:SendMessage`, `sqs:DeleteMessage`, `sqs:PurgeQueue` |
| SQS, move messages back from a dead-letter queue | `sqs:StartMessageMoveTask`, `sqs:CancelMessageMoveTask` for that queue, which also needs `sqs:ReceiveMessage` and `sqs:DeleteMessage`, and `sqs:SendMessage` for the queues the messages came from |
| Parameter Store, change a value and restore an earlier one | `ssm:PutParameter`, and `ssm:GetParameter` to restore. AWS keeps up to 100 versions |
| Parameter Store, delete a parameter | `ssm:DeleteParameter`. AWS cannot bring it back |

If the data of a state machine is encrypted with your own KMS key, `kms:Decrypt` for that key is needed too. The same applies to the messages of a queue, and sending some also needs `kms:GenerateDataKey`. To change secret parameters, `kms:Encrypt` is needed, and `kms:GenerateDataKey` for those of the advanced tier.

## Development

You need Go 1.26 or newer, Node.js 24 or newer and the Wails CLI:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
```

Linux also needs `libgtk-4-dev` and `libwebkitgtk-6.0-dev`.

| Command | Purpose |
|---|---|
| `wails3 dev` | Run with hot reload |
| `wails3 build` | Build into `bin/` |
| `wails3 package` | Build the installable app, on macOS `bin/cloudCommander.app` |
| `./install_macos.sh` | Build the app and install it in `/Applications`, on macOS |
| `wails3 task test` | Run all tests and checks (build first) |
| `node frontend/screenshots/shoot.mjs [name …]` | Take the screenshots for this file again with made-up data (build first, needs Chrome) |
| `./update_deps.sh` | Update the Go modules and npm packages, then build and test |
| `./release.sh` | Tag a new version, wait for the packages and publish the release. Asks before each step others can see |

On macOS, the keychain asks for your password after every build, because it knows the app only by its hash. To avoid
this, put the hash of an "Apple Development" certificate into a file `.env` (a free Apple account is enough, Xcode
creates the certificate). `security find-identity -v -p codesigning` lists the hashes:

```
MAC_SIGN_IDENTITY=0123456789ABCDEF0123456789ABCDEF01234567
```

Settings are stored in the `cloudCommander` folder of the system's configuration directory, on macOS
`~/Library/Application Support/cloudCommander`.

## License

[MIT](LICENSE)
