import AVFoundation
import Foundation

final class AudioCapturePlugin: MyGoPlugin {
    private let queue = DispatchQueue(label: "dev.mygo.audiocapture")
    private let idLock = NSLock()
    private var engine: AVAudioEngine?
    private var _activeID: String?
    private var starting = false
    private var preferredBuiltInMic = false
    private var interruption: NSObjectProtocol?

    private var activeID: String? {
        get {
            idLock.lock()
            defer { idLock.unlock() }
            return _activeID
        }
        set {
            idLock.lock()
            _activeID = newValue
            idLock.unlock()
        }
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        queue.async {
            switch method {
            case "devices":
                self.listDevices(reply)
            case "start":
                self.start(args, reply)
            case "stop":
                self.stop(args["id"] as? String, emitEnded: false)
                reply(.success(nil))
            default:
                reply(.failure(PluginFailure("NoMethod", method)))
            }
        }
    }

    private func listDevices(_ reply: @escaping PluginReply) {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playAndRecord, mode: .measurement, options: [.defaultToSpeaker, .allowBluetoothHFP])
        let inputs = session.availableInputs ?? []
        let currentUID = session.currentRoute.inputs.first?.uid
        let list: [[String: Any]] = inputs.map { port in
            [
                "id": port.uid,
                "name": port.portName,
                "kind": "microphone",
                "channels": max(1, port.channels?.count ?? 1),
                "sampleRate": Int(session.sampleRate),
                "isDefault": port.uid == currentUID || inputs.count == 1,
            ]
        }
        reply(.success(["devices": list]))
    }

    private func start(_ args: [String: Any], _ reply: @escaping PluginReply) {
        if starting || activeID != nil {
            reply(.failure(PluginFailure("Busy", "an audio capture session is already active")))
            return
        }
        starting = true
        let session = AVAudioSession.sharedInstance()
        let perm = session.recordPermission
        if perm == .denied {
            starting = false
            reply(.failure(PluginFailure("PermissionDenied", "microphone permission denied")))
            return
        }
        if perm == .undetermined {
            session.requestRecordPermission { granted in
                self.queue.async {
                    if granted {
                        self.startEngine(args, reply)
                    } else {
                        self.starting = false
                        reply(.failure(PluginFailure("PermissionDenied", "microphone permission denied")))
                    }
                }
            }
            return
        }
        startEngine(args, reply)
    }

    private func startEngine(_ args: [String: Any], _ reply: @escaping PluginReply) {
        defer { starting = false }
        let id = (args["id"] as? String).flatMap { $0.isEmpty ? nil : $0 } ?? UUID().uuidString
        let session = AVAudioSession.sharedInstance()
        let builtIn = args["builtInMic"] as? Bool ?? false
        do {
            try session.setCategory(.playAndRecord, mode: .measurement,
                                    options: builtIn ? [.defaultToSpeaker] : [.defaultToSpeaker, .allowBluetoothHFP])
            if !builtIn, let devID = args["deviceId"] as? String, !devID.isEmpty,
               let port = session.availableInputs?.first(where: { $0.uid == devID }) {
                try session.setPreferredInput(port)
            }
            try session.setActive(true)
            if builtIn {
                guard let input = session.availableInputs?.first(where: { $0.portType == .builtInMic }) else {
                    releaseSession()
                    reply(.failure(PluginFailure("NoDevice", "built-in microphone unavailable")))
                    return
                }
                try session.setPreferredInput(input)
                preferredBuiltInMic = true
                guard session.currentRoute.inputs.contains(where: { $0.portType == .builtInMic }) else {
                    releaseSession()
                    reply(.failure(PluginFailure("NoDevice", "built-in microphone unavailable")))
                    return
                }
            }
        } catch {
            releaseSession()
            reply(.failure(PluginFailure("AudioSession", error.localizedDescription)))
            return
        }

        let engine = AVAudioEngine()
        let input = engine.inputNode
        let hwFormat = input.outputFormat(forBus: 0)
        if hwFormat.sampleRate <= 0 || hwFormat.channelCount == 0 {
            releaseSession()
            reply(.failure(PluginFailure("NoDevice", "no audio input available")))
            return
        }

        let reqRate = Double(args["sampleRate"] as? Int ?? Int(hwFormat.sampleRate))
        let reqChannels = AVAudioChannelCount(max(1, min(2, args["channels"] as? Int ?? 1)))
        let frameMs = max(10, min(200, args["frameMs"] as? Int ?? 20))
        let tapFrames = AVAudioFrameCount(max(256, Int(hwFormat.sampleRate * Double(frameMs) / 1000.0)))

        guard let targetFmt = AVAudioFormat(
            commonFormat: .pcmFormatInt16,
            sampleRate: reqRate > 0 ? reqRate : hwFormat.sampleRate,
            channels: reqChannels,
            interleaved: true
        ) else {
            releaseSession()
            reply(.failure(PluginFailure("Format", "unsupported audio format")))
            return
        }

        guard let converter = AVAudioConverter(from: hwFormat, to: targetFmt) else {
            releaseSession()
            reply(.failure(PluginFailure("Format", "failed to create AVAudioConverter")))
            return
        }
        self.engine = engine
        self.activeID = id

        input.installTap(onBus: 0, bufferSize: tapFrames, format: hwFormat) { [weak self] buffer, _ in
            guard let self, self.activeID == id else { return }
            let ratio = targetFmt.sampleRate / hwFormat.sampleRate
            let outCap = AVAudioFrameCount(Double(buffer.frameLength) * ratio) + 64
            guard let outBuf = AVAudioPCMBuffer(pcmFormat: targetFmt, frameCapacity: outCap) else { return }

            var consumed = false
            var convErr: NSError?
            let status = converter.convert(to: outBuf, error: &convErr) { _, outStatus in
                if consumed {
                    outStatus.pointee = .noDataNow
                    return nil
                }
                consumed = true
                outStatus.pointee = .haveData
                return buffer
            }
            if status == .error || outBuf.frameLength == 0 { return }
            guard let ptr = outBuf.int16ChannelData?[0] else { return }
            let byteCount = Int(outBuf.frameLength) * Int(reqChannels) * MemoryLayout<Int16>.size
            let data = Data(bytes: ptr, count: byteCount)
            PluginHost.emit("audiocapture", "samples", [
                "id": id,
                "pcm16": data.base64EncodedString(),
            ])
        }

        do {
            try engine.start()
            interruption = NotificationCenter.default.addObserver(
                forName: AVAudioSession.interruptionNotification, object: session, queue: nil
            ) { [weak self] note in
                guard let raw = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
                      AVAudioSession.InterruptionType(rawValue: raw) == .began else { return }
                self?.queue.async { [weak self] in
                    guard let self, self.activeID == id else { return }
                    self.stop(id, emitEnded: false)
                    PluginHost.emit("audiocapture", "ended", ["id": id, "error": "Recording interrupted"])
                }
            }
            reply(.success([
                "id": id,
                "sampleRate": Int(targetFmt.sampleRate),
                "channels": Int(reqChannels),
            ]))
        } catch {
            stop(id, emitEnded: false)
            reply(.failure(PluginFailure("StartFailed", error.localizedDescription)))
        }
    }

    private func releaseSession() {
        let session = AVAudioSession.sharedInstance()
        if preferredBuiltInMic {
            try? session.setPreferredInput(nil)
            preferredBuiltInMic = false
        }
        try? session.setActive(false, options: .notifyOthersOnDeactivation)
    }

    private func stop(_ id: String?, emitEnded: Bool) {
        let cur = activeID
        if let id, !id.isEmpty, let cur, id != cur { return }
        activeID = nil
        if let interruption {
            NotificationCenter.default.removeObserver(interruption)
            self.interruption = nil
        }
        if let engine {
            engine.inputNode.removeTap(onBus: 0)
            engine.stop()
            self.engine = nil
            releaseSession()
        }
        if emitEnded, let cur {
            PluginHost.emit("audiocapture", "ended", ["id": cur])
        }
    }
}
