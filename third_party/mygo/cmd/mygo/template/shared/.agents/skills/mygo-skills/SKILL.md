---
name: mygo-skills
description: Use for any work on this MyGo app (github.com/egoist/mygo) - changing or fixing its UI, windows and Go code, upgrading MyGo, writing native modules in Swift, Kotlin, Rust or Zig, or inspecting and driving the running app. Loads the guidance for the task from the MyGo CLI the app pins.
---

# MyGo skills

The MyGo CLI carries its guidance for agents, matching its version. Run
it from the app's module directory, as the first of these that works:

```sh
go tool mygo skills                          # the module declares the CLI as a tool
./node_modules/.bin/mygo skills              # a project with a web frontend
go run github.com/egoist/mygo/cmd/mygo skills   # any module that requires MyGo
```

Each runs the CLI of the MyGo version in `go.mod` (or `package.json`), so
the guidance follows the app's upgrades. `skills` lists what there is, each
with when to use it. Read the one the task needs, and only that one, with
the same command: `go tool mygo skills get maintenance`, say.
