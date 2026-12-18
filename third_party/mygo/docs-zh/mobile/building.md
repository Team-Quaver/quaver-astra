# 为手机构建和发布

## 构建

```sh
mygo build -platform ios             # dist/ios-arm64/<slug>-<version>.ipa, signed
mygo build -platform ios/simulator   # dist/ios-simulator/<name>.app
mygo build -platform android         # dist/android/<slug>-<version>.apk and .aab
mygo build -platform android/arm64   # one ABI: arm64, arm or amd64
```

`.ipa` 用已安装的描述文件中最匹配应用标识符（设置了 `ios.identifier` 时是它：迁到 MyGo 之前就已定下、新版本必须作为原应用更新安装的应用的 bundle identifier）和 `ios.distribution`（默认 `app-store`，TestFlight 也用它）的那个签名，其证书在钥匙串中；它带有 App Store Connect 要求的隐私清单，根据应用代码用到的内容生成，除非项目有自己的 `ios/PrivacyInfo.xcprivacy`。如果构建中引用了 Apple 的私有方法，CLI 会拒绝构建，因为 App 审核会拒绝它。`ios.distribution` 设为 `unsigned` 时，`.ipa` 不带签名和描述文件，构建时两者都不需要，用于之后再签名，例如由侧载工具签名。

`.aab` 是 Google Play 接受的格式，`.apk` 供其他应用商店和设备安装。正式版用 `android.keystore` 签名，其密码来自 `MYGO_ANDROID_KEYSTORE_PASSWORD` 和 `MYGO_ANDROID_KEY_PASSWORD`；否则用调试密钥签名，而 Google Play 不接受调试密钥。`minSdk` 为 24 及以上时，构建会省掉 Android 已不再需要的 JAR 签名（v1）；有些手机的安装器仍要求它，可以用 `android.v1Signing` 加上。

应用的原生库为 16 KB 页的设备构建（Android 15 及以后的设备可能是 16 KB 页）：Go 和原生模块的 C 按 16 KB 页链接，APK 也把它们存放在 16 KB 边界上。构建会像 Android 那样检查 APK，并指出其 64 位 ABI 中不符合的库，比如某个插件的依赖自带的库：在这样的设备上，应用会以页大小兼容模式运行，每次启动都弹出警告，Google Play 也不接受它。

其余设置在配置的 `ios` 和 `android` 部分中（见[配置](../configuration.md)）：

```ts
export default defineConfig({
  name: "Todo",
  identifier: "dev.example.todo",
  ios: { team: "ABCDE12345", infoPlist: { NSCameraUsageDescription: "Scan receipts." } },
  android: { permissions: ["CAMERA"], keystore: "upload.jks", keyAlias: "upload" },
});
```

## 应用扩展

应用扩展是应用 `PlugIns/` 中一个独立的包，有自己的描述文件和权限：WidgetKit 小组件、ActivityKit 实时活动的 widget，或 VPN 客户端的 Network Extension（即它的 packet tunnel provider）。用 Xcode 单独构建它，然后在 `ios.extensions` 中列出：

```json
{
  "identifier": "com.example.vpn",
  "ios": {
    "extensions": [
      { "path": "build/PacketTunnel.appex", "provisioningProfile": "PacketTunnel App Store" },
      { "path": "build/ScoreWidget.appex" }
    ]
  }
}
```

iOS 的包是扁平的：扩展的 `Info.plist` 位于 `PlugIns/ScoreWidget.appex/Info.plist`，不像 macOS 的 `Contents/PlugIns`。CLI 把每个扩展复制进 `PlugIns/`，去掉 Xcode 构建时留下的签名和描述文件，并在签名应用之前用应用的证书为它签名：它的描述文件作为 `embedded.mobileprovision` 放进扩展中，扩展以该描述文件的权限签名。先签名应用自己的 Frameworks，再签名每个扩展内部的 Frameworks 与扩展本身，最后才是应用；`codesign --verify --deep --strict` 从内到外验证结果。

`provisioningProfile` 是描述文件的名称、UUID 或 `.mobileprovision` 的路径；不设置时，使用已安装的、最符合扩展标识符和 `ios.distribution` 的那个。每个扩展都需要一份匹配自己标识符与分发类型、且使用应用证书的描述文件；找不到时构建会在编译之前就停下。标识符必须以应用的标识符加一个点开头，如 `com.example.vpn.tunnel`，否则 iOS 拒绝安装；设置了 `ios.identifier` 时，应用的标识符以它为准。扩展的版本号和构建号应与应用的相同，App Store Connect 会检查。

模拟器的构建以 ad hoc 方式为扩展签名，不带描述文件；`ios.distribution: "unsigned"` 只嵌入扩展，不签名也不放描述文件，供签名工具之后为 `.ipa` 签名。在设备上运行 `mygo dev` 时用开发描述文件为它们签名，开发应用 `com.example.vpn.dev` 以 `com.example.vpn.dev.tunnel` 携带扩展：在应用的代码中从 `Bundle.main.bundleIdentifier` 得出扩展的标识符。

## 发布

`mygo publish` 上传 `mygo build` 为当前版本生成的产物，或 `-file` 指定的文件。

```sh
mygo build -platform ios && mygo publish -platform ios
mygo build -platform android && mygo publish -platform android -track beta
```

**iOS** 用 `xcrun altool` 把 `.ipa` 上传到 App Store Connect，处理完成后会出现在 TestFlight 中。上传需要团队的 API 密钥（App Store Connect › 用户和访问 › 集成），密钥从不出现在命令行中：

| 变量 | |
|---|---|
| `MYGO_ASC_KEY_ID` | 密钥的 ID |
| `MYGO_ASC_ISSUER_ID` | 签发者的 ID |
| `MYGO_ASC_KEY` | 其 `.p8` 文件的路径 |

**Android** 通过 Google Play 的 Android Publisher API 上传 `.aab`：创建一次编辑，上传应用包，在轨道上创建发布，然后提交；任何一步失败都会删除这次编辑。`MYGO_PLAY_SERVICE_ACCOUNT` 是服务账号 JSON 密钥的路径，也可以是 JSON 本身，便于在 CI 的密钥中使用；该账号需要在 Play 管理中心中有应用的访问权限。`-track` 默认是 `internal`，也可以是 `alpha`、`beta`、`production` 或某个封闭测试轨道的名称。应用的第一次上传只能在 Google Play 管理中心中完成；尚未经过审核的应用只接受 `-status draft` 的发布。

上传的目标包就是应用的 `identifier`；设置了 `android.identifier` 时是它：这是 Android 的包名，用于包名在迁到 MyGo 之前就已定下、新版本必须作为原应用更新安装的应用。

## 链接、图标和启动画面

```ts
export default defineConfig({
  ios: {
    associatedDomains: ["example.com"],
    launchScreen: { background: "#102030", image: "resources/logo.png" },
    backgroundModes: ["audio", "remote-notification"],
  },
  android: {
    appLinks: ["example.com"],
    adaptiveIcon: { foreground: "resources/icon-foreground.png", background: "#102030" },
    splash: "#102030",
  },
});
```

**链接**：你的域名下的 https URL 会打开应用，并传给 `App.OnOpenURL`。`ios.associatedDomains` 让应用带上 `applinks:example.com` 签名（自带服务的值，如 `webcredentials:example.com`，保持原样）；应用 ID 需要“关联域”能力，主机需要提供 `apple-app-site-association` 文件。`android.appLinks` 为每个主机添加一个经过验证的 intent filter（`*.example.com` 包括其子域名，`example.com/s` 只包括这个路径），每个主机需要提供列出该应用及其签名密钥的 `/.well-known/assetlinks.json`。

**Android 的图标**：`android.adaptiveIcon` 是 Android 8.0 及以上的启动器图标，一张 432×432 或更大的 PNG，叠在一种颜色上。启动器会把它裁成中间的 72/108，并可能移动它，所以重要的内容要放在那里。旧系统仍显示 `icon`。

**启动画面**：`ios.launchScreen` 是一种颜色、居中显示在其上的一张图片，或两者兼有，不需要 storyboard：CLI 把它们编译进应用的资源目录，并在 `UILaunchScreen` 中引用。图片是 3 倍屏尺寸的 PNG，所以 600×600 像素的标志占 200×200 点。`android.splash` 是应用启动时系统所显示画面的颜色，应用图标显示在它上面；`android.splashDark` 是系统处于深色模式时这个画面的颜色；`android.hideSplashIcon` 在 Android 12 及以上不放这个图标，用于首屏自己会显示 logo 的应用。

**后台模式**：`ios.backgroundModes` 是应用的 `UIBackgroundModes`，加上插件要求的那些。

## 可执行文件

在 Go 代码之外还要运行一个自带程序的应用（如 VPN 客户端运行它的代理核心），在 Android 上把这个程序作为原生库发布：由原生模块以 `kotlin/src/main/jniLibs/arm64-v8a/lib<name>.so` 携带，每个 ABI 一份。Android 只允许应用执行它在 `nativeLibraryDir` 中的文件（W^X，从 targetSdk 29 起），而默认情况下应用的库留在 APK 中，不压缩，直接从中加载，所以这个目录是空的。`android.extractNativeLibs` 让安装器把它们解压到那里：

```json
{
  "android": { "extractNativeLibs": true }
}
```

之后应用可以在 `context.applicationInfo.nativeLibraryDir + "/lib<name>.so"` 找到这个可执行文件。这些库会压缩发布，解压后会再占一份空间，所以除非应用要执行其中一个，否则不要开启。

这样的可执行文件要按 16 KB 页链接（`-Wl,-z,max-page-size=16384`），和 Android 自己的库一样：在 16 KB 页的设备或模拟器上，按 4 KB 页链接的程序一启动就会崩溃。

只为部分 ABI 构建的可执行文件（如只有 `arm64-v8a`）会把应用限制在这些 ABI 上，这样不会有哪个 ABI 的构建缺了它：

```json
{
  "android": { "extractNativeLibs": true, "abis": ["arm64"] }
}
```

之后 `mygo build -platform android` 只构建这些 ABI，`mygo dev` 会拒绝其他 ABI 的设备或模拟器。无论哪种构建，原生模块里 Go 没有为之构建的 ABI 的库都不会进 APK：否则那种 ABI 的设备会只装上这些库，却没有应用本身。
