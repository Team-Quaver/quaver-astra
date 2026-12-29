import CoreLocation
import Foundation

final class LocationPlugin: NSObject, MyGoPlugin, CLLocationManagerDelegate {
    private let manager = CLLocationManager()
    // Finds the device once, for current: a manager's updates, as they start
    // and stop, cancel its request for one place.
    private let once = CLLocationManager()
    private var waitingFix: [PluginReply] = []
    private var waitingAuth: [(Bool) -> Void] = []
    // The calls of Watch that go on, which share the updates.
    private var watches: Set<Int> = []

    override init() {
        super.init()
        for m in [manager, once] {
            m.delegate = self
            m.desiredAccuracy = kCLLocationAccuracyBest
        }
    }

    private var granted: Bool {
        let s = manager.authorizationStatus
        return s == .authorizedWhenInUse || s == .authorizedAlways
    }

    /// Whether the app may know where the device is, once the user has said.
    private func ask(_ then: @escaping (Bool) -> Void) {
        guard manager.authorizationStatus == .notDetermined else { return then(granted) }
        waitingAuth.append(then)
        manager.requestWhenInUseAuthorization()
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        let denied = PluginFailure("Denied", "the app may not know where the device is")
        switch method {
        case "requestPermission":
            ask { reply(.success(["granted": $0])) }
        case "current":
            ask { [self] granted in
                guard granted else { return reply(.failure(denied)) }
                waitingFix.append(reply)
                once.requestLocation()
            }
        case "start":
            let watch = args["watch"] as? Int ?? 0
            watches.insert(watch)
            ask { [self] granted in
                guard granted else {
                    watches.remove(watch)
                    return reply(.failure(denied))
                }
                // It may have stopped while the user was asked.
                if watches.contains(watch) {
                    // Anew for each watch: updates that go on tell a device
                    // that keeps still where it is only once.
                    manager.stopUpdatingLocation()
                    manager.startUpdatingLocation()
                }
                reply(.success(nil))
            }
        case "stop":
            watches.remove(args["watch"] as? Int ?? 0)
            if watches.isEmpty { manager.stopUpdatingLocation() }
            reply(.success(nil))
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    func locationManagerDidChangeAuthorization(_ m: CLLocationManager) {
        guard m === manager, m.authorizationStatus != .notDetermined else { return }
        let auth = waitingAuth
        waitingAuth = []
        for then in auth { then(granted) }
    }

    private func encode(_ l: CLLocation) -> [String: Any] {
        ["latitude": l.coordinate.latitude, "longitude": l.coordinate.longitude, "altitude": l.verticalAccuracy >= 0 ? l.altitude : -1,
         "speed": l.speed, "heading": l.course, "accuracy": l.horizontalAccuracy, "time": Int64(l.timestamp.timeIntervalSince1970 * 1000)]
    }

    func locationManager(_ m: CLLocationManager, didUpdateLocations locations: [CLLocation]) {
        guard let l = locations.last else { return }
        let fix = encode(l)
        let list = waitingFix
        waitingFix = []
        for r in list { r(.success(fix)) }
        if m === manager, !watches.isEmpty { PluginHost.emit("location", "fix", fix) }
    }

    func locationManager(_ m: CLLocationManager, didFailWithError error: Error) {
        // A watch goes on.
        guard m === once else { return }
        let list = waitingFix
        waitingFix = []
        for r in list { r(.failure(PluginFailure("Failed", error.localizedDescription))) }
    }
}
