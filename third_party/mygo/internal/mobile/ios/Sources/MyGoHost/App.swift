// The iOS host of MyGo: the app's delegates, which start Go, and the
// bridge between Go and UIKit. Go runs on a thread of its own and makes
// its calls (HostCalls) through mygo_drain on the main thread; events go
// to Go through mygo_event.

import UIKit
import os

/// The way to Go.
enum Go {
    /// The descriptor of the process's standard error before Go took it,
    /// where the app's output still goes, as Xcode and simctl show it.
    static var stderr: Int32 = -1
    static let log = OSLog(subsystem: Bundle.main.bundleIdentifier ?? "mygo", category: "app")

    /// Sends an event Go does not answer.
    static func send(_ msg: [UInt8]) { _ = ask(msg) }

    /// Sends an event and returns Go's answer, nil when Go answers none
    /// (the event is not one it answers, or Go is not running yet).
    @discardableResult
    static func ask(_ msg: [UInt8]) -> [UInt8]? {
        var msg = msg
        var reply: UnsafeMutablePointer<UInt8>? = nil
        var n = 0
        msg.withUnsafeMutableBufferPointer { p in
            mygo_event(p.baseAddress, p.count, Thread.isMainThread ? 1 : 0, &reply, &n)
        }
        guard let reply else { return nil }
        defer { mygo_free(reply) }
        return Array(UnsafeBufferPointer(start: reply, count: n))
    }

    /// Decodes Go's answer to an event, or nil when there is none.
    static func answer<T>(_ msg: [UInt8], _ decode: (inout WireReader) -> T) -> T? {
        guard let reply = ask(msg) else { return nil }
        return reply.withUnsafeBytes { buf in
            var r = WireReader(buf)
            return decode(&r)
        }
    }

    static func start() {
        stderr = dup(2)
        var host = mygo_host(
            call: { msg, len, reply, replyLen in
                let out = dispatchCall(Host.shared, UnsafeRawBufferPointer(start: msg, count: len))
                guard let out, let reply, let replyLen else {
                    reply?.pointee = nil
                    replyLen?.pointee = 0
                    return
                }
                let p = malloc(max(out.count, 1))!.assumingMemoryBound(to: UInt8.self)
                out.withUnsafeBufferPointer { b in
                    if let base = b.baseAddress { p.update(from: base, count: out.count) }
                }
                reply.pointee = p
                replyLen.pointee = out.count
            },
            post: {
                DispatchQueue.main.async { mygo_drain() }
            },
            log: { isError, line, len in
                guard let line else { return }
                let s = String(decoding: UnsafeBufferPointer(start: line, count: len), as: UTF8.self)
                os_log("%{public}@", log: Go.log, type: isError != 0 ? .error : .default, s)
                if Go.stderr >= 0 {
                    var b = Array(s.utf8)
                    b.append(10)
                    _ = b.withUnsafeBytes { write(Go.stderr, $0.baseAddress, $0.count) }
                }
            })
        mygo_start(&host)
    }
}

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        UNUserNotificationCenter.current().delegate = Host.shared
        registerPlugins()
        Go.start()
        return true
    }

    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let c = UISceneConfiguration(name: nil, sessionRole: session.role)
        c.delegateClass = SceneDelegate.self
        return c
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken token: Data) {
        PluginHost.applicationEvent(.pushToken(token))
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        PluginHost.applicationEvent(.pushError(error))
    }

    func application(_ application: UIApplication, didDiscardSceneSessions sessions: Set<UISceneSession>) {
        Scenes.discarded(sessions)
    }

    func applicationDidReceiveMemoryWarning(_ application: UIApplication) { Go.send(Event.memoryWarning()) }
    func applicationWillTerminate(_ application: UIApplication) { Go.ask(Event.terminating()) }
}

/// The windows of their own scenes, on iPad (WindowOptions.OwnScene): a scene
/// asked for with the window's number, in which it's the whole content. iOS may
/// disconnect a scene in the background and connect it again, keeping its session,
/// which keeps the window; the window closes as the session goes.
enum Scenes {
    static let activity = "dev.mygo.window"
    static var sessions: [Int: UISceneSession] = [:]
    /// Those asked for that haven't connected, and those of them no longer wanted.
    static var pending = Set<Int>()
    static var unwanted = Set<Int>()

    static var available: Bool {
        UIDevice.current.userInterfaceIdiom == .pad && UIApplication.shared.supportsMultipleScenes
    }

    static func open(_ w: HostWindow) {
        unwanted.remove(w.id)
        if pending.contains(w.id) { return }
        let request: UISceneSessionActivationRequest
        if let s = sessions[w.id] {
            request = UISceneSessionActivationRequest(session: s)
        } else {
            let a = NSUserActivity(activityType: activity)
            a.userInfo = ["window": w.id]
            request = UISceneSessionActivationRequest(role: .windowApplication, userActivity: a)
            pending.insert(w.id)
        }
        UIApplication.shared.activateSceneSession(for: request) { error in
            pending.remove(w.id)
            FileHandle.standardError.write(Data("mygo: opening a window: \(error)\n".utf8))
        }
    }

    static func close(_ id: Int) {
        if pending.contains(id) { unwanted.insert(id) }
        guard let s = sessions.removeValue(forKey: id) else { return }
        // Back to the app's first, rather than out of the app, where iPadOS would
        // go from the only window on screen.
        if let main = Host.shared.window?.windowScene?.session {
            UIApplication.shared.activateSceneSession(for: UISceneSessionActivationRequest(session: main)) { _ in }
        }
        UIApplication.shared.requestSceneSessionDestruction(s, options: nil)
    }

    /// The user closed these: their windows close.
    static func discarded(_ all: Set<UISceneSession>) {
        for s in all {
            guard let id = s.userInfo?["window"] as? Int, sessions[id] === s else { continue }
            sessions[id] = nil
            if Host.shared.windows[id] != nil { Go.send(Event.closedByPage(id: id)) }
        }
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    /// The MyGo window this scene is, for one of its own; 0 for the app's first.
    private var ownWindow = 0

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let own = options.userActivities.first(where: { $0.activityType == Scenes.activity })?.userInfo?["window"] as? Int
            ?? session.userInfo?["window"] as? Int
        if let id = own {
            Scenes.pending.remove(id)
            // A window of its own, unless it's of an earlier run, which the
            // system brings back, or wanted no more.
            guard let hw = Host.shared.windows[id], Scenes.unwanted.remove(id) == nil else {
                UIApplication.shared.requestSceneSessionDestruction(session, options: nil)
                return
            }
            let w = UIWindow(windowScene: scene)
            let holder = UIViewController()
            let c = Navigation.shared.controller(hw)
            holder.addChild(c)
            c.view.frame = holder.view.bounds
            c.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            holder.view.addSubview(c.view)
            c.didMove(toParent: holder)
            w.rootViewController = holder
            w.makeKeyAndVisible()
            window = w
            ownWindow = id
            session.userInfo = ["window": id]
            Scenes.sessions[id] = session
            scene.title = c.title
            hw.reportSize()
            return
        }
        if Host.shared.window != nil {
            // A second of the app's first, which the user asked the system for:
            // the app has one such window.
            UIApplication.shared.requestSceneSessionDestruction(session, options: nil)
            return
        }
        let w = UIWindow(windowScene: scene)
        w.rootViewController = Host.shared.root
        w.makeKeyAndVisible()
        window = w
        Host.shared.window = w
        let urls = Self.openedURLs(options.urlContexts) + options.userActivities.compactMap { $0.webpageURL?.absoluteString }
        if !urls.isEmpty { Go.send(Event.openURLs(urls: urls)) }
    }

    func scene(_ scene: UIScene, openURLContexts contexts: Set<UIOpenURLContext>) {
        Go.send(Event.openURLs(urls: Self.openedURLs(contexts)))
    }

    /// The URLs the app is asked to open. A document opened in place (the
    /// app's file associations) is outside the app's sandbox: the app may
    /// read and write it once it starts accessing it, which it keeps doing,
    /// as for the documents of Dialog.Open.
    static func openedURLs(_ contexts: Set<UIOpenURLContext>) -> [String] {
        contexts.map { c in
            if c.url.isFileURL && c.options.openInPlace { _ = c.url.startAccessingSecurityScopedResource() }
            return c.url.absoluteString
        }
    }

    func scene(_ scene: UIScene, continue activity: NSUserActivity) {
        if let url = activity.webpageURL { Go.send(Event.openURLs(urls: [url.absoluteString])) }
    }

    func sceneDidDisconnect(_ scene: UIScene) {
        // Not closed: its session stays, and the system may connect it again, for
        // which the view lets go of the scene's window.
        if ownWindow != 0, let c = window?.rootViewController?.children.first {
            c.willMove(toParent: nil)
            c.view.removeFromSuperview()
            c.removeFromParent()
        }
        window?.rootViewController = nil
        window = nil
        if ownWindow == 0, Host.shared.window?.windowScene === scene {
            Host.shared.window = nil
        }
    }

    func sceneDidBecomeActive(_ scene: UIScene) {
        Go.send(Event.active(active: true))
        if UIApplication.shared.supportsMultipleScenes { Go.send(Event.windowFront(id: ownWindow)) }
    }

    func sceneWillResignActive(_ scene: UIScene) {
        let others = UIApplication.shared.connectedScenes.filter { $0 !== scene && $0.activationState == .foregroundActive }
        if others.isEmpty { Go.send(Event.active(active: false)) }
    }

    // Waits for Go: it must stop drawing before the app is in the background,
    // where iOS ends apps that use the GPU. The app is there once none of its
    // scenes is on screen.
    func sceneDidEnterBackground(_ scene: UIScene) {
        let shown = UIApplication.shared.connectedScenes.contains {
            $0 !== scene && ($0.activationState == .foregroundActive || $0.activationState == .foregroundInactive)
        }
        if !shown { Go.ask(Event.background(background: true)) }
    }

    func sceneWillEnterForeground(_ scene: UIScene) { Go.ask(Event.background(background: false)) }
}

/// The view controller of the app's window, whose view holds the app's
/// windows, the one in front last.
final class RootViewController: UIViewController, UIScrollViewDelegate {
    /// Where the keyboard is, on the screen, nil while it's away.
    var keyboardFrame: CGRect?
    /// UIKit tells a scroll view of a tap on the status bar, the only way it
    /// tells: this one shows nothing, and tells Go.
    private let statusBarTap = UIScrollView()
    /// A view of no size at the top of the keyboard's layout guide: as the
    /// guide moves, the view lays out again (keyboardFollowsGuide).
    private let keyboardTop = UIView()
    /// A hidden view used briefly inside keyboardChanged to ask UIKit for the
    /// system keyboard's CASpringAnimation parameters.
    private let keyboardProxy = UIView()
    /// Ends the wait for the animation of the keyboard's last notification,
    /// nil once it's over: the guide lags behind the keyboard till then.
    private var keyboardSettling: DispatchWorkItem?
    /// What the app asked of the system's bars and the screen's orientation.
    var barStyle = "auto"
    var barsHidden = false
    var orientations: UIInterfaceOrientationMask = .all

    override var preferredStatusBarStyle: UIStatusBarStyle {
        switch barStyle {
        case "light": return .lightContent
        case "dark": return .darkContent
        default: return .default
        }
    }
    override var prefersStatusBarHidden: Bool { barsHidden }
    override var prefersHomeIndicatorAutoHidden: Bool { barsHidden }
    override var supportedInterfaceOrientations: UIInterfaceOrientationMask { orientations }
    override var childForStatusBarHidden: UIViewController? { nil }

    override func loadView() {
        view = UIView()
        view.backgroundColor = .systemBackground
        statusBarTap.scrollsToTop = true
        statusBarTap.delegate = self
        statusBarTap.contentSize = CGSize(width: 1, height: 3)
        statusBarTap.contentOffset = CGPoint(x: 0, y: 1)
        statusBarTap.frame = CGRect(x: 0, y: 0, width: 1, height: 1)
        view.addSubview(statusBarTap)
        keyboardTop.isHidden = true
        keyboardTop.isUserInteractionEnabled = false
        keyboardTop.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(keyboardTop)
        keyboardProxy.isHidden = true
        keyboardProxy.isUserInteractionEnabled = false
        view.addSubview(keyboardProxy)
        NSLayoutConstraint.activate([
            keyboardTop.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            keyboardTop.topAnchor.constraint(equalTo: view.keyboardLayoutGuide.topAnchor),
            keyboardTop.widthAnchor.constraint(equalToConstant: 0),
            keyboardTop.heightAnchor.constraint(equalToConstant: 0),
        ])
        let nc = NotificationCenter.default
        nc.addObserver(self, selector: #selector(keyboardChanged(_:)), name: UIResponder.keyboardWillChangeFrameNotification, object: nil)
        nc.addObserver(self, selector: #selector(keyboardChanged(_:)), name: UIResponder.keyboardWillHideNotification, object: nil)
        nc.addObserver(self, selector: #selector(settingsChanged), name: UIAccessibility.reduceMotionStatusDidChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(settingsChanged), name: UIContentSizeCategory.didChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(localeChanged), name: NSLocale.currentLocaleDidChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(timeZoneChanged), name: .NSSystemTimeZoneDidChange, object: nil)
        registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (_: RootViewController, _) in
            Go.send(Event.themeChanged())
        }
    }

    func scrollViewShouldScrollToTop(_ s: UIScrollView) -> Bool {
        Go.send(Event.statusBarTapped())
        return false
    }

    @objc func settingsChanged() { Go.send(Event.themeChanged()) }
    @objc func localeChanged() { Go.send(Event.localeChanged()) }
    @objc func timeZoneChanged() {
        NSTimeZone.resetSystemTimeZone()
        Go.send(Event.timeZoneChanged(id: TimeZone.current.identifier))
    }

    @objc func keyboardChanged(_ n: Notification) {
        let duration = n.userInfo?[UIResponder.keyboardAnimationDurationUserInfoKey] as? Double ?? 0
        var target: CGRect?
        if n.name != UIResponder.keyboardWillHideNotification {
            target = (n.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? NSValue)?.cgRectValue
        }
        // A keyboard that ends below the screen or has zero size (e.g. floating on iPad)
        // covers none of the window.
        if let t = target, t.isEmpty || t.minY >= screenHeight { target = nil }

        let animate = duration > 0 && !UIAccessibility.isReduceMotionEnabled
        if animate && isKeyboardAnimating && target == keyboardTo { return }
        if !isKeyboardAnimating && target == keyboardFrame { return }

        var from = keyboardFrame ?? away(target)
        // After a rotation, the previous frame may be in the old orientation's
        // coordinates below the new screen edge.
        if let f = from, f.minY > screenHeight {
            from = CGRect(x: f.minX, y: screenHeight, width: f.width, height: f.height)
        }
        keyboardFrom = from
        keyboardTo = target
        keyboardSpring = nil
        isKeyboardAnimating = false
        keyboardProxy.layer.removeAllAnimations()

        let surfaces = Host.shared.windows.values.compactMap { $0 as? SurfaceWindow }
        if animate, from != nil, !surfaces.isEmpty {
            // The content moves with the keyboard, frame by frame, rather than
            // to where it ends as it starts to move. Ask UIKit to animate a
            // hidden proxy view with the keyboard's curve (normally a
            // CASpringAnimation for curve 7) so our frames match the system's.
            keyboardProxy.frame = CGRect(x: 0, y: 0, width: 0, height: 0)
            let curve = n.userInfo?[UIResponder.keyboardAnimationCurveUserInfoKey] as? UInt ?? 7
            UIView.animate(withDuration: duration, delay: 0, options: [UIView.AnimationOptions(rawValue: curve << 16)]) {
                self.keyboardProxy.frame = CGRect(x: 0, y: 1, width: 0, height: 0)
            }
            if let s = keyboardProxy.layer.animation(forKey: "position") as? CASpringAnimation,
               s.mass > 0, s.stiffness > 0 {
                keyboardSpring = KeyboardSpring(
                    mass: Double(s.mass), stiffness: Double(s.stiffness),
                    damping: Double(s.damping), velocity: Double(s.initialVelocity),
                    settling: max(duration, s.settlingDuration))
            }
            keyboardProxy.layer.removeAllAnimations()
            keyboardStart = CACurrentMediaTime()
            keyboardStepped = false
            keyboardDuration = keyboardSpring?.settling ?? duration
            isKeyboardAnimating = true
            let gen = keyboardGen &+ 1
            keyboardGen = gen
            // UIKit may do synchronous setup after posting the notification
            // before Core Animation commits the keyboard's transaction at the
            // end of this run-loop turn; re-anchor the start once that turn ends.
            DispatchQueue.main.async { [weak self] in
                guard let self, self.isKeyboardAnimating, self.keyboardGen == gen, !self.keyboardStepped else { return }
                self.keyboardStart = CACurrentMediaTime()
            }
            for w in surfaces { w.requestFrame() }
        } else {
            keyboardDuration = 0
            setKeyboard(target)
        }

        // Wait once per notification, not once per frame of stepKeyboard.
        keyboardSettling?.cancel()
        let settled = DispatchWorkItem { [weak self] in
            guard let self else { return }
            self.keyboardSettling = nil
            if self.isKeyboardAnimating {
                self.isKeyboardAnimating = false
                self.keyboardSpring = nil
                self.setKeyboard(self.keyboardTo)
            }
            if self.keyboardFollowsGuide() {
                for w in Host.shared.windows.values { w.reportSize() }
            }
        }
        keyboardSettling = settled
        let settleDelay = max(duration > 0 ? duration : 0.25, keyboardDuration) + 0.1
        DispatchQueue.main.asyncAfter(deadline: .now() + settleDelay, execute: settled)
    }

    private struct KeyboardSpring {
        let mass: Double, stiffness: Double, damping: Double, velocity: Double, settling: Double

        func progress(at t: Double) -> Double {
            guard t > 0 else { return 0 }
            let w0 = sqrt(stiffness / mass)
            let zeta = damping / (2 * sqrt(stiffness * mass))
            let x: Double
            if abs(zeta - 1) < 1e-6 {
                x = exp(-w0 * t) * (1 + (w0 - velocity) * t)
            } else if zeta < 1 {
                let wd = w0 * sqrt(1 - zeta * zeta)
                x = exp(-zeta * w0 * t) * (cos(wd * t) + ((zeta * w0 - velocity) / wd) * sin(wd * t))
            } else {
                let s = w0 * sqrt(zeta * zeta - 1)
                let r1 = -zeta * w0 + s
                let r2 = -zeta * w0 - s
                let c1 = (-velocity - r2) / (r1 - r2)
                x = c1 * exp(r1 * t) + (1 - c1) * exp(r2 * t)
            }
            return 1 - x
        }
    }

    /// The keyboard's frame as it moves: from where it was to where it goes,
    /// along the system's keyboard animation curve, sampled right before Go
    /// draws each frame.
    private var keyboardFrom: CGRect?
    private var keyboardTo: CGRect?
    private var keyboardStart: CFTimeInterval = 0
    private var keyboardDuration: Double = 0
    private var keyboardSpring: KeyboardSpring?
    private var keyboardStepped = false
    private var keyboardGen = 0
    private(set) var isKeyboardAnimating = false

    private var screenHeight: CGFloat { view.window?.screen.bounds.height ?? view.bounds.height }

    /// A frame like r just below the screen, where a keyboard comes from.
    private func away(_ r: CGRect?) -> CGRect? {
        guard let r else { return nil }
        return CGRect(x: r.minX, y: screenHeight, width: r.width, height: r.height)
    }

    /// Advances the keyboard frame to where the system animation stands at time
    /// (the display link's targetTimestamp), right before Go draws that frame.
    func stepKeyboard(at time: CFTimeInterval) {
        guard isKeyboardAnimating else { return }
        guard let from = keyboardFrom else {
            isKeyboardAnimating = false
            return
        }
        keyboardStepped = true
        let to = keyboardTo ?? away(from)!
        let elapsed = max(0, time - keyboardStart)
        let p: Double
        let done: Bool
        if let s = keyboardSpring {
            p = s.progress(at: elapsed)
            done = elapsed >= s.settling || (elapsed >= 0.05 && abs(1 - p) < 0.001)
        } else {
            let t = min(1, elapsed / keyboardDuration)
            p = 1 - pow(1 - t, 3)
            done = t >= 1
        }
        if done {
            isKeyboardAnimating = false
            keyboardSpring = nil
            setKeyboard(keyboardTo)
            return
        }
        let e = CGFloat(p)
        setKeyboard(CGRect(x: from.minX + (to.minX - from.minX) * e, y: from.minY + (to.minY - from.minY) * e,
                           width: from.width + (to.width - from.width) * e, height: from.height + (to.height - from.height) * e))
    }

    private func setKeyboard(_ frame: CGRect?) {
        if frame != keyboardFrame {
            keyboardFrame = frame
            for w in Host.shared.windows.values { w.reportSize() }
        }
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        _ = keyboardFollowsGuide()
        for w in Host.shared.windows.values { w.reportSize() }
    }

    /// Moves the keyboard showing to where its layout guide is, when the
    /// keyboard moved without UIKit telling: folding an iPhone Duo with the
    /// keyboard up moves it (half-open it takes the half below the fold), and
    /// no keyboard notification comes. The guide also stands at the bottom
    /// of the safe area while the keyboard comes up or floats, which says
    /// nothing of it: only a guide above that counts, and only once the
    /// keyboard's own animation is over. It reports whether it moved it.
    private func keyboardFollowsGuide() -> Bool {
        guard keyboardSettling == nil, !isKeyboardAnimating, let frame = keyboardFrame, let screen = view.window?.screen else { return false }
        let guide = view.keyboardLayoutGuide.layoutFrame
        if guide.minY >= view.bounds.maxY - view.safeAreaInsets.bottom - 0.5 { return false }
        let top = view.convert(CGPoint(x: 0, y: guide.minY), to: screen.coordinateSpace).y
        if abs(top - frame.minY) <= 0.5 { return false }
        keyboardFrame = CGRect(x: frame.minX, y: top, width: frame.width, height: screen.bounds.maxY - top)
        return true
    }

    override func viewSafeAreaInsetsDidChange() {
        super.viewSafeAreaInsetsDidChange()
        for w in Host.shared.windows.values { w.reportSize() }
    }

    override var childForStatusBarStyle: UIViewController? { nil }
}

/// A window of the app: a view filling the screen, which shows a page or
/// native UI.
class HostWindow: UIView {
    let id: Int
    /// The surface showing this window under it, as a web view in native UI.
    weak var holder: SurfaceWindow?
    /// It opens in a scene of its own, on iPad.
    var ownScene = false
    private var lastSize: [Double] = []
    private var lastReserved = Reserved()

    init(id: Int) {
        self.id = id
        super.init(frame: Host.shared.root.view.bounds)
        autoresizingMask = [.flexibleWidth, .flexibleHeight]
        // The edge of the vertical bar may change with no layout to follow.
        #if canImport(UIKit, _version: 9127.1)
        if #available(iOS 27.1, *) {
            registerForTraitChanges(UITraitCollection.systemTraitsAffectingVerticalBarEdge) { (w: HostWindow, _) in
                w.reportSize()
            }
        }
        #endif
    }

    required init?(coder: NSCoder) { fatalError() }

    /// How much of this window the keyboard covers: only that of the scene the
    /// user is typing in, of those an iPad may show side by side.
    private var keyboardCover: CGFloat {
        guard let frame = Host.shared.root.keyboardFrame, let w = window,
              w.windowScene?.activationState == .foregroundActive else { return 0 }
        let local = convert(frame, from: w.screen.coordinateSpace)
        return max(0, bounds.maxY - local.minY)
    }

    /// What the system keeps of the window, as Resized tells it.
    private struct Reserved: Equatable {
        var divisions: [Double] = []
        var occlusions: [Double] = []
        var verticalBar = ""
    }

    /// The active reserved regions and the edge of the vertical bar, of iOS
    /// 27.1 and later (the iPhone Duo): none before it, or built with an
    /// Xcode whose SDK has no such API.
    private var reserved: Reserved {
        var r = Reserved()
        // UIKit 9127.1 is that of the iOS 27.1 SDK, which has them.
        #if canImport(UIKit, _version: 9127.1)
        if #available(iOS 27.1, *) {
            let flat = { (regions: [UIView.ReservedRegion]) in
                regions.flatMap { [Double($0.frame.minX), Double($0.frame.minY), Double($0.frame.width), Double($0.frame.height)] }
            }
            r.divisions = flat(reservedRegions(kind: .division))
            r.occlusions = flat(reservedRegions(kind: .occlusion))
            let rtl = effectiveUserInterfaceLayoutDirection == .rightToLeft
            switch traitCollection.verticalBarEdge {
            case .leading: r.verticalBar = rtl ? "right" : "left"
            case .trailing: r.verticalBar = rtl ? "left" : "right"
            default: break
            }
        }
        #endif
        return r
    }

    /// Tells Go the window's size and what covers it, when they changed.
    func reportSize() {
        var s = holder == nil ? safeAreaInsets : .zero
        // A large title, in the scroll view standing for the page's
        // content, covers the page further down than the bars.
        if holder == nil, let top = (superview?.next as? ScreenController)?.topInset { s.top = max(s.top, top) }
        let scale = window?.screen.scale ?? traitCollection.displayScale
        let size = [Double(bounds.width), Double(bounds.height), Double(scale), Double(s.top), Double(s.left),
                    Double(s.bottom), Double(s.right), Double(keyboardCover)]
        let r = holder == nil ? reserved : Reserved()
        if size == lastSize && r == lastReserved || bounds.width == 0 { return }
        lastSize = size
        lastReserved = r
        Go.send(Event.resized(id: id, width: size[0], height: size[1], scale: size[2], safeTop: size[3],
                              safeLeft: size[4], safeBottom: size[5], safeRight: size[6], keyboard: size[7],
                              divisions: r.divisions, occlusions: r.occlusions, verticalBar: r.verticalBar))
    }

    override func safeAreaInsetsDidChange() {
        super.safeAreaInsetsDidChange()
        reportSize()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        reportSize()
    }

    func close() { removeFromSuperview() }
    func focus() {}
    func setBackground(_ color: UIColor) { backgroundColor = color }
}

extension UIColor {
    /// The color of 0xRRGGBBAA.
    convenience init(rgba v: Int) {
        self.init(red: CGFloat((v >> 24) & 0xff) / 255, green: CGFloat((v >> 16) & 0xff) / 255,
                  blue: CGFloat((v >> 8) & 0xff) / 255, alpha: CGFloat(v & 0xff) / 255)
    }

    var rgba: Int {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        getRed(&r, green: &g, blue: &b, alpha: &a)
        func c(_ v: CGFloat) -> Int { Int((min(max(v, 0), 1) * 255).rounded()) }
        return c(r) << 24 | c(g) << 16 | c(b) << 8 | c(a)
    }
}
