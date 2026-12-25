# cloudCommander

Desktop app for macOS, Linux and Windows that gives quick access to AWS resources, starting with Step Functions, ECS
and their CloudWatch Logs. It is in early development: you can add stages and
sign in to several AWS accounts at once, but not see any resources yet.

Installed versions update themselves from the GitHub releases, after asking you.

The roadmap is in [docs/PLAN.md](docs/PLAN.md) (German).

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
| `wails3 task test` | Run all tests and checks (build first) |

Settings are stored in the `cloudCommander` folder of the system's configuration directory, on macOS
`~/Library/Application Support/cloudCommander`.

## License

[MIT](LICENSE)
