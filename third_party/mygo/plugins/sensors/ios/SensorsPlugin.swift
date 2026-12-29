import CoreMotion
import Foundation

final class SensorsPlugin: MyGoPlugin {
    private let motion = CMMotionManager()
    private let queue = OperationQueue()
    // The intervals of the calls of Watch that go on, by sensor, which share its updates.
    private var watches: [String: [Int: Double]] = [:]

    private func send(_ sensor: String, _ x: Double, _ y: Double, _ z: Double) {
        PluginHost.emit("sensors", sensor, ["X": x, "Y": y, "Z": z, "T": Int64(Date().timeIntervalSince1970 * 1000)])
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        let sensor = args["sensor"] as? String ?? ""
        let watch = args["watch"] as? Int ?? 0
        switch method {
        case "start":
            guard available(sensor) else { return reply(.failure(PluginFailure("NoSensor", sensor))) }
            watches[sensor, default: [:]][watch] = max(Double(args["intervalMs"] as? Int ?? 100), 10) / 1000
        case "stop":
            guard watches[sensor]?.removeValue(forKey: watch) != nil else { return reply(.success(nil)) }
        default: return reply(.failure(PluginFailure("NoMethod", method)))
        }
        listen(sensor)
        reply(.success(nil))
    }

    private func available(_ sensor: String) -> Bool {
        switch sensor {
        case "accelerometer": return motion.isAccelerometerAvailable
        case "gyroscope": return motion.isGyroAvailable
        case "magnetometer": return motion.isMagnetometerAvailable
        default: return false
        }
    }

    /// Reads a sensor as often as the watch of the shortest interval asks, and
    /// no more once none is left.
    private func listen(_ sensor: String) {
        let every = watches[sensor]?.values.min()
        switch sensor {
        case "accelerometer":
            guard let every else { return motion.stopAccelerometerUpdates() }
            motion.accelerometerUpdateInterval = every
            motion.startAccelerometerUpdates(to: queue) { [weak self] d, _ in
                // Core Motion counts in gravities, and the way gravity pulls: on
                // a table it says -1 for z, where Android's sensor says 9.81.
                if let a = d?.acceleration { self?.send(sensor, a.x * -9.81, a.y * -9.81, a.z * -9.81) }
            }
        case "gyroscope":
            guard let every else { return motion.stopGyroUpdates() }
            motion.gyroUpdateInterval = every
            motion.startGyroUpdates(to: queue) { [weak self] d, _ in
                if let r = d?.rotationRate { self?.send(sensor, r.x, r.y, r.z) }
            }
        case "magnetometer":
            guard let every else { return motion.stopMagnetometerUpdates() }
            motion.magnetometerUpdateInterval = every
            motion.startMagnetometerUpdates(to: queue) { [weak self] d, _ in
                if let m = d?.magneticField { self?.send(sensor, m.x, m.y, m.z) }
            }
        default: break
        }
    }
}
