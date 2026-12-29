# cloudCommander

Desktop app for macOS, Linux and Windows that gives quick access to AWS resources, starting with Step Functions, ECS
and their CloudWatch Logs. It is in early development: you can sign in to
several AWS accounts at once, look at Step Functions and the ECS tasks they start, and compare two stages side by side.

Installed versions update themselves from the GitHub releases, after asking you.

The roadmap is in [docs/PLAN.md](docs/PLAN.md) (German).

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
| ECS | `ecs:ListClusters`, `ecs:DescribeClusters`, `ecs:ListServices`, `ecs:DescribeServices`, `ecs:ListTasks`, `ecs:DescribeTasks`, `ecs:DescribeTaskDefinition`, `ecs:ListTaskDefinitions`, `ecs:ListServiceDeployments`, `ecs:DescribeServiceRevisions` |
| Lambda | `lambda:ListFunctions`, `lambda:GetFunctionConfiguration`, `lambda:ListAliases`, `lambda:ListEventSourceMappings`, `lambda:GetPolicy`, `logs:FilterLogEvents`, `cloudwatch:GetMetricData` |
| ECR | `ecr:DescribeRepositories`, `ecr:DescribeImages`, `ecr:DescribeImageScanFindings` |
| EC2 | `ec2:DescribeInstances`, `ec2:DescribeInstanceStatus`, `ec2:DescribeInstanceTypes`, `ec2:DescribeVolumes`, `ec2:DescribeImages`, `ec2:GetConsoleOutput`, `cloudwatch:GetMetricData`, `cloudwatch:ListMetrics` |
| SQS | `sqs:ListQueues`, `sqs:GetQueueAttributes`, `sqs:ListDeadLetterSourceQueues`, `sqs:ListMessageMoveTasks`, `lambda:ListEventSourceMappings`, `cloudwatch:GetMetricData` |
| Dashboards | `cloudwatch:ListDashboards`, `cloudwatch:GetDashboard`, `cloudwatch:GetMetricData`, `cloudwatch:DescribeAlarms`, `logs:StartQuery`, `logs:GetQueryResults`, `logs:StopQuery`, `logs:FilterLogEvents` |
| CloudWatch Logs | `logs:GetLogEvents`, `logs:DescribeLogGroups`, `logs:DescribeLogStreams` |
| Numbers of a service | `cloudwatch:GetMetricData`, `application-autoscaling:DescribeScalableTargets`, `elasticloadbalancing:DescribeTargetHealth` |

Without `logs:DescribeLogGroups` and `logs:DescribeLogStreams`, only the list of log groups is missing. Without the last row, and without `ecs:ListServiceDeployments`, `ecs:DescribeServiceRevisions` and
`ecs:ListTaskDefinitions`, only these parts are missing in the view of a service.
Without `lambda:ListAliases`, `lambda:ListEventSourceMappings` and `lambda:GetPolicy`, a function has no aliases or triggers, and without `logs:FilterLogEvents` no invocations.
Without `ecr:DescribeImageScanFindings`, only the vulnerabilities of images are missing.
Of the permissions for EC2, only `ec2:DescribeInstances` is needed to list the instances. Without the others, only these parts are missing.
Of the permissions for SQS, only `sqs:ListQueues` and `sqs:GetQueueAttributes` are needed to list the queues. Without the others, only these parts are missing.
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
| SQS, look at messages | `sqs:ReceiveMessage`, `sqs:ChangeMessageVisibility`. SQS counts this as an attempt to process a message. A stage that is read-only does not allow it. The button is the confirmation, there is no dialog |
| SQS, send and delete messages, purge a queue | `sqs:SendMessage`, `sqs:DeleteMessage`, `sqs:PurgeQueue` |
| SQS, move messages back from a dead-letter queue | `sqs:StartMessageMoveTask`, `sqs:CancelMessageMoveTask` for that queue, which also needs `sqs:ReceiveMessage` and `sqs:DeleteMessage`, and `sqs:SendMessage` for the queues the messages came from |

If the data of a state machine is encrypted with your own KMS key, `kms:Decrypt` for that key is needed too. The same applies to the messages of a queue, and sending some also needs `kms:GenerateDataKey`.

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
