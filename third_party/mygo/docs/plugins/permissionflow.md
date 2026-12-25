# PermissionFlow

The permissionflow plugin checks and asks for the permissions the system
keeps for the user to give apps, such as Accessibility, Screen Recording
and the microphone, and guides the user to where they give them. On
macOS, its guide opens the right page of System Settings and follows the
window with instructions for adding the app. It is all Go, with no
JavaScript package and nothing to `mygo.Use`. Pages reach it through
the app's own bindings.

```go
import "github.com/egoist/mygo/plugins/permissionflow"

st, err := permissionflow.Check(permissionflow.Accessibility)
if err == nil && st != permissionflow.Granted {
	st, err = permissionflow.Guide(ctx, permissionflow.Accessibility, permissionflow.GuideOptions{})
}
```

[examples/permissionflow](../../examples/permissionflow) lists the
permissions of the system with their status, and asks for them both ways.

## The permissions

| Permission | macOS | Windows | Prompt (`Request`) | macOS panel (`Guide`) |
| --- | --- | --- | --- | --- |
| `Accessibility` | yes | — | yes | yes |
| `ScreenRecording` | yes | — | yes | yes |
| `InputMonitoring` | yes | — | yes | yes |
| `FullDiskAccess` | yes, by reading a protected file | — | — | yes |
| `AppManagement` | Check can't tell | — | — | yes |
| `DeveloperTools` | Check can't tell | — | — | yes |
| `Microphone` | yes | yes | macOS | — |
| `Camera` | yes | yes | macOS | — |
| `Calendars` | yes | — | yes | — |
| `Reminders` | yes | — | yes | — |
| `Bluetooth` | yes | — | yes | yes |
| `MediaAppleMusic` | Check can't tell | — | — | yes |

Where a system keeps no such permission, as Windows keeps nothing but the
microphone and the camera from desktop apps, and Linux nothing from apps
outside sandboxes, the functions return `errors.ErrUnsupported`.
`Allowed` folds that in: it reports whether the app may use what a
permission guards, because the app has it or because the system doesn't
ask, and is false in browsers.

On macOS 27 through 27.2, `Accessibility.Title()` is **Device Control and
Data Access**. Since [macOS 27.3](https://developer.apple.com/documentation/macos-release-notes/macos-27_3-release-notes)
it is **System & App Protection Override**. `Check(Accessibility)` checks
for control of all apps. If the user allows only specific apps, it
returns `Denied` even though the system may allow those individual actions.

## On phones

On iOS and Android the plugin keeps `Camera`, `Microphone`, `Photos`,
`Contacts` and `Notifications`, and on Android also `Location`,
`Bluetooth`, `Calendars` and `FullDiskAccess`, asked for with the
system's prompt. The app declares each one it asks for, in its Info.plist
on iOS and among `android.permissions` on Android, without which
`Request` returns `ErrUsageDescription`.

On Android `FullDiskAccess` is All files access, which lets the app read
and write any file of the shared storage by its path, such as
`os.ReadFile("/sdcard/Download/notes.txt")`. From Android 11 it is a
switch in Settings, with no prompt: `Guide` opens the app's switch and
returns when the user turns it on. Android 10 and earlier ask with the
storage prompt, through `Request`. The app declares all three
permissions; with `MANAGE_EXTERNAL_STORAGE`, `mygo build` also keeps
Android 10's access by path (`requestLegacyExternalStorage`):

```json
"android": {
  "permissions": ["MANAGE_EXTERNAL_STORAGE", "READ_EXTERNAL_STORAGE", "WRITE_EXTERNAL_STORAGE"]
}
```

```go
st, err := permissionflow.Request(ctx, permissionflow.FullDiskAccess) // the prompt, before Android 11
if err == nil && st != permissionflow.Granted {
	st, err = permissionflow.Guide(ctx, permissionflow.FullDiskAccess, permissionflow.GuideOptions{})
}
```

Google Play lets only some kinds of apps, such as file managers and
backup apps, declare `MANAGE_EXTERNAL_STORAGE`. To read files the user
chooses, `Dialog.Open` needs no permission: it shows the system's picker
and gives copies of the files.

## Checking and asking

`Check` reports a `Status` without asking the user: `Granted`, `Denied`,
`Restricted` (blocked by system policy or parental controls), `NotDetermined`
(not asked yet), or `Unknown` when the system can't tell.
macOS doesn't tell whether it has asked for Accessibility, Screen
Recording and Input Monitoring, which are `Denied` until granted, and
reports a change of Screen Recording only after the app starts again.

`Request` asks with the system's prompt when one is available. For
`Accessibility` on macOS 27.3 and later, the app can appear under
**Recently Requested** without a prompt. The prompts of the microphone,
the camera, calendars, reminders and Bluetooth need the app's Info.plist
to say why it asks
(`macos.infoPlist` in `mygo.config.ts`):

```ts
export default defineConfig({
  macos: {
    infoPlist: {
      NSMicrophoneUsageDescription: "Notes records the voice memos you start.",
    },
  },
});
```

macOS ends an app that asks without it, so `Request` returns
`ErrUsageDescription` instead. A program run outside an app bundle, as
with `go run`, asks for the app that started it, such as the terminal,
which gets the permission.

`Wait` waits until the app has a permission, or the context is done.

## The guide

`Guide` opens the page of the system's settings (`OpenSettings` only
opens it) and waits for the user to give the permission. On macOS, a
panel follows the window on pages where the user can add apps. It keeps
System Settings in focus and hides when the user switches apps.

On macOS 27.3 and later, the panel shows numbered steps to the right
of System Settings, or on the left when there isn't room on the right.

- For **System & App Protection Override**, `Guide` first requests access
  for the running app so it can appear under **+ → Recently Requested**.
  If it isn't listed, the user can pick **Choose App…**. For full
  control, the user chooses **Override System Protections**, reviews
  each warning, acknowledges each one with **OK** if they agree, then
  confirms the choice in System Settings.
- For **Full Disk Access**, [macOS 27.3 removed the direct link](https://developer.apple.com/documentation/macos-release-notes/macos-27_3-release-notes#System-Settings).
  Both `OpenSettings` and `Guide` open **Privacy & Security** and ask
  Settings to scroll to the row. The user clicks **Full Disk Access**,
  then **+** below the app list.
- For **Screen Recording**, the user clicks **+** under **Screen &
  System Audio Recording**. When a file picker opens, the panel shows
  the app's icon. Dragging it into the file list selects the app, even
  outside Applications. The user clicks **Add** and can choose **Later**
  to keep setting up the app before restarting it.

The panel highlights the current step using the positions and sizes of
menus and sheets and the result of a drag. It needs no access to the
contents of other windows. If it misses a sheet, the user can click
a step to select it. Clicking the **Recently Requested** step shows the
drag card for **Choose App…**. Only the system's permission check
determines the status. On older versions, the panel appears below System
Settings and the user drags the app straight into the list.

The card shows the running app's bundle by default. `GuideOptions.App`
changes the path and `Name` changes the label. When the path names another
app, `Guide` skips the request for Recently Requested. The status is
always that of the caller.

`Guide` returns the status when the app has the permission, when the
user closes the panel or System Settings, or when the context is done.
One panel shows at a time: another `Guide` closes the one before. On
Windows, it opens Settings at Privacy & security and returns when the
app has the permission or the context is done.

Call `Request`, `Wait` and `Guide` from a goroutine, not from the main
thread, which they would block: bound methods and event handlers of pages
run on goroutines of their own. `OpenSettings` and `Guide` need `App.Run`
started.

## Notice

The original guide follows [PermissionFlow](https://github.com/jaywcjlove/PermissionFlow)
(MIT, © 小弟调调). Its license is in
[NOTICE.md](../../plugins/permissionflow/NOTICE.md).

The guide on macOS 27.3 and later draws on Skydive’s design. It highlights
the current step beside System Settings and lets users drag the app into
the file picker. MyGo implements both guides in Go.
