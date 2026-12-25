# Configuration

`mygo.config.ts`, at the root of a project, describes the app and how the
CLI develops and builds it. Its default export is the configuration, typed
by `defineConfig` from the `mygo-cli` package that projects depend on, so
editors complete and document every field:

```ts
import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "My App",
  slug: "my-app",
  identifier: "com.example.myapp",
  version: "1.2.0",
  copyright: "© 2026 Example Inc.",

  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",

  resources: ["third_party/licenses"],
  urlSchemes: ["myapp"],
  fileAssociations: [{ ext: ["md"], name: "Markdown Document", mimeType: "text/markdown" }],

  i18n: { dir: "locales", source: "en" },
  updates: { publicKey: "…", github: "you/my-app" },
  macos: { signingIdentity: "Developer ID Application: Jane Doe (TEAMID)" },
  windows: { certificate: "certs/code-signing.pfx" },
  linux: { maintainer: "Jane Doe <jane@example.com>" },
});
```

Every field is optional. The configuration can also be JSON, in
[mygo.json](#mygojson), as projects of [native UI](ui/README.md) have it: they
have no JavaScript, and no frontend to develop or build, so they leave out
the fields of [the frontend](#development-and-the-frontend).

## The app

| Field | Default | |
|---|---|---|
| `name` | the directory's name | the name users see: the app, its executable, menus, installers; Windows can show another, [`windows.displayName`](#windows) |
| `slug` | the name in lower case, with hyphens between its words, e.g. `my-app` of `My App`; Chinese characters take their most common Mandarin reading without tones, each its own word, and kana and Hangul their romanization, e.g. `yun-yin-le` of `云音乐`, `ramen` of `ラーメン` | the name of the app's files where a name must be plain ASCII: the disk images of macOS and the installers of Windows, the Linux executable, its desktop entry, icon, Debian and RPM packages and `/opt` directory, the [update archives](updates.md) of every platform, the variables of the [install scripts](distribution.md#install-scripts-for-macos-and-windows) and the MIME types the app defines; lower-case letters and digits with single hyphens between them. Set it to choose another, as `cloud-music` for `云音乐`, and keep it once the app is released (see [Linux](distribution.md#linux)) |
| `identifier` | `com.mygo.` and the name's letters and digits, e.g. `com.mygo.myapp` | a reverse DNS name unique to the app, e.g. `com.example.myapp`; systems key preferences, permissions and registrations on it |
| `version` | `0.1.0` | the version of the app, which `App.Version()` returns and updates compare |
| `copyright` | | the copyright notice of the app, in its `Info.plist` (macOS) and file properties (Windows) |
| `publisher` | the copyright notice without its "©" and years, e.g. `Example Inc.` of `© 2026 Example Inc.` | who makes the app: the publisher that Settings > Apps lists for the installed app on Windows, and its company in the file properties |
| `license` | `license` in package.json | the SPDX license expression of the app, such as `MIT` or `Apache-2.0 WITH LLVM-exception`, which the RPM package and the PKGBUILD of Arch Linux record |
| `icon` | `resources/icon.png` when it exists | a square PNG, ideally 1024×1024; its name with `-dev`, as `icon-dev.png`, beside it is the development app's, when it exists |
| `main` | `.` | the Go package of the app, relative to the project |

## Development and the frontend

| Field | Default | |
|---|---|---|
| `devUrl` | | the dev server that `mygo dev` points the app at, an `http(s)` URL; windows load it for URLs without a scheme, such as `/` |
| `devCommand` | | runs in the project directory while `mygo dev` runs, e.g. a Vite dev server; the app starts once `devUrl` answers |
| `buildCommand` | | builds the frontend before `mygo build` compiles the app |
| `frontendDist` | | the directory of the built frontend, which `mygo build` embeds into the app; `mygo dev` serves it from disk when there is no `devUrl` |
| `bindings` | `frontend/src/mygo.ts` when `frontend/package.json` depends on `mygo-runtime`, else `src/mygo.ts` when package.json at the root does, else `mygo.ts` when the configuration has a frontend (`devUrl`, `devCommand`, `buildCommand` or `frontendDist`); none for an app without one, such as one of [native UI](ui/README.md) | where `mygo generate` writes the TypeScript client |
| `out` | `dist` | where `mygo build` writes the builds, one directory per platform |
| `webBasePath` | relative URLs | the directory serving the browser app, as `/` or `/app/`, for [path routing](ui/navigation.md#browser-history) with `mygo dev -web` and `mygo build -platform web` |

See [the frontend](frontend.md#how-pages-load) for how they fit together.
New projects set `out` to `build`, apart from Vite's `dist`.

## Integration

| Field | |
|---|---|
| `resources` | files and directories copied into the app of every platform, next to the contents of the `resources` directory, under their base names; see [resources](distribution.md#resources), and [platform resources](distribution.md#platform-resources) for the files of one platform |
| `resourcesExclude` | files of the `resources` directory left out of the apps: patterns of their paths there, such as `["**/*.psd", "design"]`, where `**` matches any number of directories; Go source files are always left out. See [leaving files out](distribution.md#leaving-files-out) |
| `urlSchemes` | the URL schemes the app opens, such as `myapp` for `myapp://…`, which reach `App.OnOpenURL`; see [deep links](app.md#deep-links) |
| `fileAssociations` | the file types the app opens, which reach `App.OnOpenFile`; on Android they also make the app a target of the Share sheet; see [file associations](app.md#file-associations) |

Each file association has:

| Field | |
|---|---|
| `ext` | the file name extensions, without dots: `["md", "markdown"]` |
| `name` | what the files are: `"Markdown Document"` |
| `mimeType` | their MIME type, by which Linux identifies files; the app defines an unregistered one (`x-`), and without one `application/x-<app>-<ext>` |
| `role` | `Editor` (the default) or `Viewer`, on macOS |
| `platforms` | the build platforms that register the association: `darwin`, `windows`, `linux`, `ios` or `android`; omitted or empty means every platform |

## i18n

The catalogs of the app's messages, a JSON file per language; see
[Languages](i18n.md). Without `i18n`, the app ships English only.

| Field | Default | |
|---|---|---|
| `dir` | `locales` | the directory of the catalogs, `<tag>.json` for each language the app ships (`de.json`, `zh-Hant.json`); a Go package of its own, where `mygo generate` writes the Go functions of the messages |
| `source` | `en` | the language the app is written in, whose catalog has every message and which the others fall back to |

## updates

Signed [auto-updates](updates.md). `publicKey` and one of `github` and
`url` are required.

| Field | Default | |
|---|---|---|
| `publicKey` | | the contents of `mygo-update.pub`, from `mygo keygen` |
| `github` | | a public repository, `owner/name`, whose releases hold the updates |
| `tagPrefix` | `v` | what precedes the version in release tags; another prefix, such as `desktop-v`, makes apps find the newest release tagged with it rather than the repository's latest |
| `url` | | instead of `github`, the HTTPS URL of a directory holding the updates |
| `s3` | | the bucket that serves `url`, which `mygo build -upload` uploads to: `bucket`, and optionally `prefix`, its directory, `region` (default: `AWS_REGION`, else `us-east-1`), `endpoint`, of a compatible service such as Cloudflare R2, and `pathStyle` (see [publishing to S3](updates.md#publishing-to-s3)) |
| `privateKey` | | the path of `mygo-update.key`, for `mygo build`; the `MYGO_UPDATER_PRIVATE_KEY` environment variable, holding the key, takes precedence |
| `publicKeys` | | [post-quantum public keys](updates.md#post-quantum-signatures) by algorithm, such as `ml-dsa-65`, from `mygo keygen -algorithm`: updates are signed with each too, and apps install only updates each signed |
| `privateKeys` | | the paths of their secret keys, by algorithm; `MYGO_UPDATER_PRIVATE_KEY_<ALGORITHM>`, as `MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65`, takes precedence |
| `changelog` | `CHANGELOG.md` when it exists | a Markdown file whose `## <version>` section becomes the release notes |
| `deltas` | `3` | how many earlier versions get a [delta update](updates.md#delta-updates); `0` for none |

## macos

| Field | Default | |
|---|---|---|
| `icon` | | the icon as an asset catalog, an `Assets.car` or an Icon Composer `.icon`, beside the `.icns` of `icon`; or an `.icns` in its place. Its name with `-dev`, as `AppIcon-dev.icon`, beside it is the development app's, when it exists. See [the icon](distribution.md#name-icon-and-version) |
| `minimumSystemVersion` | `13.0` | the oldest macOS the app runs on, 13.0 or later: Go's programs need macOS 13 |
| `signingIdentity` | `-`, ad hoc | the identity that signs the app and its disk image, e.g. `Developer ID Application: Jane Doe (TEAMID)` |
| `signCommand` | | instead of `codesign`, a command that signs the app bundle, with `%1` for its path, on any system, e.g. with rcodesign on Linux. See [signing off a Mac](distribution.md#signing-off-a-mac) |
| `entitlements` | | a property list of entitlements to sign the app with |
| `provisioningProfile` | | a profile embedded as `Contents/embedded.provisionprofile` before signing; must match the app's identifier, entitlements and signing identity; cannot be used with ad-hoc signing. See [provisioning profiles](distribution.md#provisioning-profiles) |
| `helperEntitlements` | | property lists of entitlements for code among the resources, by its path there, e.g. `{ "bin/server": "server.entitlements.plist" }`; other code keeps the entitlements it is signed with. See [helper executables](distribution.md#helper-executables) |
| `extensions` | | prebuilt app extensions and system extensions, as a share extension or a Network Extension's content filter, each `path`, its `.appex` or `.systemextension`, signed with its own entitlements: copied into `Contents/PlugIns/` (an `.appex`) or `Contents/Library/SystemExtensions/` (a `.systemextension`) and signed with the app's identity, keeping those entitlements and its profile; `mygo dev` leaves them out. See [app extensions](distribution.md#app-extensions) and [system extensions](distribution.md#system-extensions) |
| `infoPlist` | | keys added to the app's `Info.plist`, replacing MyGo's, e.g. `NSCameraUsageDescription` |
| `dmgTitle` | `name` | the volume name of the disk image |
| `formats` | `["dmg"]` | what `mygo build` packages the app in: `dmg`, a disk image, and `pkg`, an installer package (see [the installer package](distribution.md#the-installer-package)) |
| `installerIdentity` | | the identity that signs the installer package, as `Developer ID Installer: Jane Doe (TEAMID)` |
| `notarize` | | notarizes the app and the disk image of production builds: `keychainProfile`, the profile of `xcrun notarytool store-credentials`, and optionally `keychain`, the keychain holding it |

See [macOS](distribution.md#macos).

## windows

| Field | Default | |
|---|---|---|
| `icon` | | an `.ico` for the executable, the installer and the uninstaller, in place of the one rendered from `icon`, e.g. with small sizes drawn separately. Its name with `-dev`, as `app-dev.ico`, beside it is the development app's, when it exists. See [the icon](distribution.md#name-icon-and-version) |
| `displayName` | `name` | the name Windows shows the app by: its Start menu and desktop shortcuts, its entry in Settings > Apps, the installer's title and messages, and the product name in the executable's file properties. The executable, its install folder and the files named after `name` or `slug` keep their names, e.g. `天气助手` for an app named `weather`, whose executable stays `weather.exe` |
| `installDirName` | `name` | the name of the folder the installer installs the app in, `%LOCALAPPDATA%\Programs\<installDirName>`, e.g. an ASCII `ZhiLian` for an app named `智链`; the executable, the shortcuts, the entry in Settings > Apps and everything else users see keep the name. No path separators, `:*?"<>\|`, or `.` and `..`. Changing it moves new installs only. See [the installer](distribution.md#the-installer) |
| `certificate` | | a code signing certificate (`.pfx`) for the executable, the unsigned executables and libraries among the resources, and the installer; its password comes from `MYGO_WINDOWS_CERTIFICATE_PASSWORD` |
| `signCommand` | | instead of `certificate`, a command that signs a file, with `%1` for its path |
| `timestampUrl` | `http://timestamp.digicert.com` | the time stamping server of `certificate` |
| `installerInclude` | | an NSIS script that the installer includes, e.g. `build/installer.nsh`, whose `customInit`, `customInstall`, `customUnInstallBefore` and `customUnInstall` macros run when the installer starts, at the end of the install, in the uninstall right after closing the app (before deleting shortcuts and registry keys), and in the uninstall before the app's folder is removed; `customUnPage` adds an uninstaller page before the confirm page, and `customUnConfirmShow` and `customUnConfirmLeave` run on the confirm page. See [installer hooks](distribution.md#installer-hooks) |
| `packageIdentity` | | external-location MSIX (sparse) package identity (`{ name, publisher, applicationId }`) declared as an `<msix>` element in the embedded Win32 application manifest |

See [Windows](distribution.md#windows).

## linux

| Field | Default | |
|---|---|---|
| `maintainer` | `author` in package.json, else `name` | `Name <email>`, the maintainer of the Debian and RPM packages and of the PKGBUILD |
| `comment` | | a short description, for the desktop entry and the packages |
| `categories` | `["Utility"]` | the categories of the desktop entry, which place it in application menus |
| `depends` | | packages the app needs besides GTK and WebKitGTK, by package format (`deb`, `rpm` and `arch`), or as a list of Debian packages mapped to the Arch Linux and RPM packages MyGo knows |
| `webview` | `true` | `false` for an app that shows no web page, as one of native UI: the Debian and RPM packages and the PKGBUILD depend on GTK alone, and install.sh and `mygo doctor` do not ask for WebKitGTK |
| `command` | none | a command that runs the app, or a list of names, as `["my-app", "ma"]`, which adds a short one: `/usr/bin/<command>` from the Debian and RPM packages and the PKGBUILD, `~/.local/bin/<command>` from install.sh, for each |
| `formats` | `["deb", "rpm", "pkgbuild"]` | the packages `mygo build` writes, of `deb`, `rpm`, `pkgbuild` and `appimage` (the [AppImage](distribution.md#appimage), whose runtime `mygo build` downloads); the archive with install.sh is always written, as install.sh updates the app from it and the PKGBUILD packages it, so `[]` writes it alone |

See [Linux](distribution.md#linux).

## ios

| Field | Default | |
|---|---|---|
| `identifier` | `identifier` | the iOS app's bundle identifier, for one settled before, as an app moving to MyGo that updates the one it replaces: iOS builds and their development app use it, the other platforms `identifier` |
| `minimumSystemVersion` | `"17.0"` | the oldest iOS the app runs on |
| `team` | | the ID of the Apple developer team that signs the app for devices |
| `provisioningProfile` | the installed one that best fits | the profile to sign with: its name, UUID or the path of a `.mobileprovision` |
| `distribution` | `"app-store"` | what the build is for: `app-store` (and TestFlight), `ad-hoc`, `development` or `enterprise`; or `unsigned`, an `.ipa` with no signature or profile, which needs neither, signed later, as a sideloading tool signs it |
| `buildNumber` | `version` | `CFBundleVersion`, which must grow with every upload of a version |
| `orientations` | both | the orientations the app turns to on iPhones, `portrait` and `landscape`; iPads take every one |
| `multipleWindows` | `false` | lets `WindowOptions.OwnScene` open windows of the system's own on iPad |
| `associatedDomains` | | the hosts of universal links, as `example.com`, which reach `App.OnOpenURL`; the profile needs the capability Associated Domains |
| `darkIcon` | | a PNG for the dark Home Screen appearance on iOS 18 and later, alongside the default `icon` |
| `tintedIcon` | | a grayscale PNG for the tinted Home Screen appearance on iOS 18 and later, alongside the default `icon` |
| `launchScreen` | | what shows as the app launches: `background`, a color, and `image`, a file |
| `backgroundModes` | | the app's `UIBackgroundModes`, as `audio`, with those its plugins ask for |
| `extensions` | | prebuilt app extensions, as a WidgetKit widget, a Live Activity's widget or a Network Extension, each `path`, its `.appex`, and `provisioningProfile`: copied into `PlugIns/` and signed with their own profiles (see [App extensions](mobile/building.md#app-extensions)) |
| `infoPlist` | | extra keys of Info.plist, which replace MyGo's own, as usage descriptions |

## android

| Field | Default | |
|---|---|---|
| `identifier` | `identifier` | the Android app's package, for one settled before, as an app moving to MyGo that updates the one it replaces: Android builds, their development app and Google Play's uploads use it, the other platforms `identifier` |
| `minSdk` | `26` | the oldest Android API level the app runs on |
| `versionCode` | from `version` | the integer version Google Play orders uploads by: major × 10000 + minor × 100 + patch |
| `permissions` | | permissions the manifest declares besides INTERNET and notifications, as `CAMERA` |
| `keystore` | the debug key | the keystore of the upload key that signs release builds, its passwords from `MYGO_ANDROID_KEYSTORE_PASSWORD` and `MYGO_ANDROID_KEY_PASSWORD` |
| `keyAlias` | | the alias of the upload key in the keystore |
| `appLinks` | | the domains the app opens links of, as `example.com`, or a domain and the one path it opens, as `example.com/s` |
| `receiveSharedText` | `false` | list the app in the Android Share sheet for plain text and links (`text/plain`), delivered to [`App.OnOpenShare`](app.md#shared-text-on-android) |
| `cleartextLocalhost` | `false` | lets the app reach `localhost`, `127.0.0.1` and `::1` over plain http, which Android refuses before Android 16, for a server of its own on the loopback. Development builds always have it, and the dev server's host too |
| `adaptiveIcon` | | the launcher's icon, in layers: `foreground`, a square PNG, and `background`, a color |
| `splash` | the theme's | the color that shows as the app launches, as `#102030` |
| `splashDark` | `splash` | the color that shows as the app launches while the system is in dark mode |
| `hideSplashIcon` | `false` | leaves the app's icon off the splash of Android 12 and later, for an app whose first screen shows its own logo |
| `extractNativeLibs` | `false` | extracts the native libraries on install, so the app can exec an executable it ships as `lib<name>.so` (see [Executables](mobile/building.md#executables)) |
| `abis` | all three | the ABIs the app is built for, as `arm64`, `arm` or `amd64`: for native modules with prebuilt libraries for some only, as an executable (see [Executables](mobile/building.md#executables)) |
| `v1Signing` | `false` | signs the APK with the JAR signature (v1) too, which some phones' installers still ask for |
| `launcherAlias` | | the launcher entry's fully qualified name, as `com.example.app.MainActivity`, for an app replacing one whose launcher activity had it: launchers keep its home-screen icons and pinned shortcuts. The entry is an activity-alias of MyGo's activity, the only one the launcher shows |
| `disableNavigationBarContrast` | `false` | let the app supply the three-button navigation bar background without Android's contrast scrim on Android 10 and later |
| `tvBanner` | | the banner of Android TV's launcher, a 320x180dp PNG or vector drawable (`.xml`): the app then has an entry on a TV's launcher and needs no touchscreen |
| `gradle` | | the Gradle Wrapper: `mirror`, the URL of a directory serving Gradle's distributions as services.gradle.org does, which the wrapper downloads Gradle from, and `networkTimeout`, how long it waits on that download in milliseconds (default `10000`; see [Downloads behind a slow or closed network](mobile/building.md#downloads-behind-a-slow-or-closed-network)) |

See [Building and publishing for phones](mobile/building.md).

## Computed configuration

The configuration is code, so it can compute fields: read the version from
package.json, or a signing identity from the environment of CI. The default
export may also be a function, which can be async, of the command running
(`"dev"`, `"build"`, `"generate"` or `"init"`):

```ts
import { defineConfig } from "mygo-cli";
import pkg from "./package.json" with { type: "json" };

export default defineConfig(({ command }) => ({
  name: command === "dev" ? "My App (dev)" : "My App",
  version: pkg.version,
  macos: {
    signingIdentity: process.env.MACOS_SIGNING_IDENTITY ?? "-",
  },
}));
```

## How it runs

The CLI evaluates `mygo.config.ts` with [Bun](https://bun.sh), or else
Node.js 22.6 or later, in the project directory, and checks the result.
Node.js runs TypeScript by removing the types, so the file may use type
annotations but not syntax that generates code, such as `enum`. What the
file prints goes to the terminal, apart from the CLI's output. `mygo dev`
reloads the app when the file changes, but not when files it imports do.

## mygo.json

The configuration can be JSON instead, in `mygo.json`, which needs no
JavaScript runtime to read; `mygo init -template native` makes one:

```json
{
  "name": "My App",
  "identifier": "com.example.myapp",
  "devUrl": "http://localhost:5173",
  "macos": { "signingIdentity": "Developer ID Application: Jane Doe (TEAMID)" }
}
```

It has the same fields. A project has either `mygo.config.ts` or
`mygo.json`, not both.
