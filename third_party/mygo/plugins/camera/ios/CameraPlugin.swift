import AVFoundation
#if targetEnvironment(simulator)
import CoreML
#endif
import ImageIO
import UIKit
import Vision

private final class PreviewView: UIView, AVCapturePhotoCaptureDelegate, AVCaptureMetadataOutputObjectsDelegate {
    override class var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }
    let session = AVCaptureSession()
    let output = AVCapturePhotoOutput()
    /// The answers of the photos being taken, by their settings' id.
    var waiting: [Int64: PluginReply] = [:]
    var id = 0
    // seen is when each code in view was last read: one is told as it comes into view.
    var seen: [String: CFTimeInterval] = [:]

    func start(front: Bool, codes: Bool) {
        (layer as! AVCaptureVideoPreviewLayer).session = session
        (layer as! AVCaptureVideoPreviewLayer).videoGravity = .resizeAspectFill
        AVCaptureDevice.requestAccess(for: .video) { granted in
            guard granted else { return }
            let position: AVCaptureDevice.Position = front ? .front : .back
            guard let d = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: position),
                  let input = try? AVCaptureDeviceInput(device: d) else { return }
            self.session.beginConfiguration()
            if self.session.canAddInput(input) { self.session.addInput(input) }
            if self.session.canAddOutput(self.output) { self.session.addOutput(self.output) }
            if codes {
                let m = AVCaptureMetadataOutput()
                if self.session.canAddOutput(m) {
                    self.session.addOutput(m)
                    // The types it reads can be set once it is in the session.
                    if m.availableMetadataObjectTypes.contains(.qr) { m.metadataObjectTypes = [.qr] }
                    m.setMetadataObjectsDelegate(self, queue: .main)
                }
            }
            self.session.commitConfiguration()
            DispatchQueue.global(qos: .userInitiated).async { self.session.startRunning() }
        }
    }

    func stop() {
        DispatchQueue.global(qos: .userInitiated).async { self.session.stopRunning() }
    }

    func metadataOutput(_ o: AVCaptureMetadataOutput, didOutput objects: [AVMetadataObject], from c: AVCaptureConnection) {
        let now = CACurrentMediaTime()
        // A code unread for a second has left the view.
        seen = seen.filter { now - $0.value <= 1 }
        for case let code as AVMetadataMachineReadableCodeObject in objects {
            guard let text = code.stringValue, seen.updateValue(now, forKey: text) == nil else { continue }
            PluginHost.emit("camera", "code", ["id": id, "text": text])
        }
    }

    func photoOutput(_ o: AVCapturePhotoOutput, didFinishProcessingPhoto photo: AVCapturePhoto, error: Error?) {
        let answer: Result<Any?, PluginFailure>
        if let data = photo.fileDataRepresentation() {
            let path = NSTemporaryDirectory() + UUID().uuidString + ".jpg"
            do {
                try data.write(to: URL(fileURLWithPath: path))
                answer = .success(["path": path])
            } catch {
                answer = .failure(PluginFailure("Failed", error.localizedDescription))
            }
        } else {
            answer = .failure(PluginFailure("Failed", error?.localizedDescription ?? "no photo"))
        }
        // The output calls this on a queue of its own.
        let id = photo.resolvedSettings.uniqueID
        DispatchQueue.main.async { self.waiting.removeValue(forKey: id)?(answer) }
    }
}

final class CameraPlugin: MyGoPlugin {
    private var views: [Int: PreviewView] = [:]
    /// Where ReadCodes's images are read, one at a time: each holds its pixels while Vision reads it.
    private let codeQueue = DispatchQueue(label: "dev.mygo.camera.codes", qos: .userInitiated, autoreleaseFrequency: .workItem)

    init() {
        PluginHost.registerView("camera") { [weak self] id, args in
            let v = PreviewView()
            v.id = id
            self?.views[id] = v
            v.start(front: args["front"] as? Bool ?? false, codes: args["codes"] as? Bool ?? false)
            return v
        }
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        if method == "readCodes" {
            return readCodes(args, reply)
        }
        guard let id = args["id"] as? Int, let v = views[id] else {
            return reply(.failure(PluginFailure("NoView")))
        }
        switch method {
        case "takePhoto":
            guard !v.session.outputs.isEmpty, v.session.isRunning else {
                return reply(.failure(PluginFailure("NoCamera", "the camera is not running")))
            }
            let settings = AVCapturePhotoSettings()
            v.waiting[settings.uniqueID] = reply
            v.output.capturePhoto(with: settings, delegate: v)
        case "dispose":
            v.stop()
            views[id] = nil
            reply(.success(nil))
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    /// Reads the QR codes in an image's file with Vision, one image at a time off the main thread.
    private func readCodes(_ args: [String: Any], _ reply: @escaping PluginReply) {
        let path = args["path"] as? String ?? ""
        codeQueue.async {
            var tooLarge = false
            guard let image = CameraPlugin.decoded(path, &tooLarge) else {
                return reply(.failure(PluginFailure("BadImage", tooLarge ? "too large to read" : "not an image iOS reads")))
            }
            let request = VNDetectBarcodesRequest()
            request.symbologies = [.qr]
            #if targetEnvironment(simulator)
            // The simulator has no Neural Engine. Vision's default device fails there ("Could not create
            // inference context"), and on the CPU the later revisions find no code (iOS 27.2): the second
            // revision, on the CPU, reads them.
            if #available(iOS 17.0, *),
               let cpu = MLComputeDevice.allComputeDevices.first(where: { if case .cpu = $0 { return true } else { return false } }) {
                request.revision = VNDetectBarcodesRequestRevision2
                request.setComputeDevice(cpu, for: .main)
            }
            #endif
            do {
                try VNImageRequestHandler(cgImage: image, options: [:]).perform([request])
            } catch let e as NSError where e.domain == VNErrorDomain
                && (e.code == VNErrorCode.invalidFormat.rawValue || e.code == VNErrorCode.invalidImage.rawValue) {
                return reply(.failure(PluginFailure("BadImage", e.localizedDescription)))
            } catch {
                return reply(.failure(PluginFailure("Failed", error.localizedDescription)))
            }
            // A code of bytes that aren't text has no string: it is left out, as the camera's codes are.
            let codes = (request.results ?? []).compactMap { $0.payloadStringValue }
            reply(.success(["codes": codes]))
        }
    }

    /// The bounds of an image, as Go's (codes.go): read at most codeSide a side; refused past sideMax a side or
    /// pixelsMax, or past wholeMax where ImageIO can't decode it smaller.
    private static let codeSide = 4096
    private static let sideMax = 8 * codeSide
    private static let pixelsMax = 256 << 20
    private static let wholeMax = 16 << 20

    /// The image in a file, at most codeSide pixels a side, as macOS's decoded in Go: its size read from its
    /// header, a larger one decoded 2, 4 or 8 times smaller (JPEG, HEIF, TIFF, PNG but an interlaced one), never
    /// whole, as a small file can claim 20,000 pixels a side; another scaled down from whole, up to wholeMax.
    /// Nil where ImageIO reads none, or one past the bounds; tooLarge then says which.
    private static func decoded(_ path: String, _ tooLarge: inout Bool) -> CGImage? {
        guard let source = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil),
              CGImageSourceGetCount(source) > 0,
              let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
              let w = (props[kCGImagePropertyPixelWidth] as? NSNumber)?.intValue,
              let h = (props[kCGImagePropertyPixelHeight] as? NSNumber)?.intValue, w > 0, h > 0 else {
            return nil
        }
        if max(w, h) > sideMax || w * h > pixelsMax {
            tooLarge = true
            return nil
        }
        var factor = 1
        while max(w, h) / factor > codeSide && factor < 8 { factor *= 2 }
        let options = factor > 1 ? [kCGImageSourceSubsampleFactor: factor] as CFDictionary : nil
        guard let image = CGImageSourceCreateImageAtIndex(source, 0, options) else { return nil }
        if max(image.width, image.height) <= codeSide { return image }
        if w * h > wholeMax {
            tooLarge = true
            return nil
        }
        return CGImageSourceCreateThumbnailAtIndex(source, 0, [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceThumbnailMaxPixelSize: codeSide,
        ] as CFDictionary)
    }
}
