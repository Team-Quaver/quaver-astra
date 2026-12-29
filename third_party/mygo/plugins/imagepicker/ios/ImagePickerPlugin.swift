import PhotosUI
import UIKit
import UniformTypeIdentifiers

final class ImagePickerPlugin: NSObject, MyGoPlugin, PHPickerViewControllerDelegate, UIImagePickerControllerDelegate, UINavigationControllerDelegate, UIAdaptivePresentationControllerDelegate {
    /// The calls that wait for the user, by the picker each shows.
    private var waiting: [UIViewController: PluginReply] = [:]

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "pick":
            var cfg = PHPickerConfiguration()
            switch args["kind"] as? String {
            case "videos": cfg.filter = .videos
            case "any": cfg.filter = .any(of: [.images, .videos])
            default: cfg.filter = .images
            }
            let limit = args["limit"] as? Int ?? 1
            cfg.selectionLimit = limit < 0 ? 0 : limit
            let vc = PHPickerViewController(configuration: cfg)
            vc.delegate = self
            show(vc, reply)
        case "capture":
            guard UIImagePickerController.isSourceTypeAvailable(.camera) else {
                reply(.failure(PluginFailure("NoCamera", "the device has no camera")))
                return
            }
            let vc = UIImagePickerController()
            vc.sourceType = .camera
            vc.delegate = self
            show(vc, reply)
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    private func show(_ vc: UIViewController, _ reply: @escaping PluginReply) {
        waiting[vc] = reply
        vc.presentationController?.delegate = self
        PluginHost.present(vc)
    }

    /// The user swiped a picker away, which its own delegate does not hear of.
    func presentationControllerDidDismiss(_ c: UIPresentationController) {
        let vc = c.presentedViewController
        waiting.removeValue(forKey: vc)?(.success(vc is PHPickerViewController ? ["paths": [String]()] : ["path": ""]))
    }

    func picker(_ vc: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
        vc.dismiss(animated: true)
        guard let reply = waiting.removeValue(forKey: vc) else { return }
        let group = DispatchGroup()
        let dir = NSTemporaryDirectory() + UUID().uuidString
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        var paths = [String?](repeating: nil, count: results.count)
        let lock = NSLock()
        for (i, r) in results.enumerated() {
            let p = r.itemProvider
            guard let type = p.registeredTypeIdentifiers.first else { continue }
            group.enter()
            p.loadFileRepresentation(forTypeIdentifier: type) { url, _ in
                defer { group.leave() }
                guard let url else { return }
                let to = URL(fileURLWithPath: dir).appendingPathComponent("\(i)-" + url.lastPathComponent)
                if (try? FileManager.default.copyItem(at: url, to: to)) != nil {
                    lock.lock()
                    paths[i] = to.path
                    lock.unlock()
                }
            }
        }
        group.notify(queue: .main) { reply(.success(["paths": paths.compactMap { $0 }])) }
    }

    func imagePickerController(_ vc: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
        vc.dismiss(animated: true)
        guard let reply = waiting.removeValue(forKey: vc) else { return }
        guard let image = info[.originalImage] as? UIImage, let jpeg = image.jpegData(compressionQuality: 0.9) else {
            reply(.failure(PluginFailure("Failed", "no photo")))
            return
        }
        let path = NSTemporaryDirectory() + UUID().uuidString + ".jpg"
        do {
            try jpeg.write(to: URL(fileURLWithPath: path))
            reply(.success(["path": path]))
        } catch {
            reply(.failure(PluginFailure("Failed", error.localizedDescription)))
        }
    }

    func imagePickerControllerDidCancel(_ vc: UIImagePickerController) {
        vc.dismiss(animated: true)
        waiting.removeValue(forKey: vc)?(.success(["path": ""]))
    }
}
