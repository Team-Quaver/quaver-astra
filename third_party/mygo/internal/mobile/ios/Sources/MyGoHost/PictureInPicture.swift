// Picture in picture needs an AVPlayerLayer in the window: Go draws the
// frames, so the layer hides behind the content, where the video shows.

import AVKit
import UIKit

private final class PlayerView: UIView {
    override class var layerClass: AnyClass { AVPlayerLayer.self }
    var playerLayer: AVPlayerLayer { layer as! AVPlayerLayer }
}

final class PictureInPicture: NSObject, AVPictureInPictureControllerDelegate {
    static let shared = PictureInPicture()

    private final class Video {
        let player: Int
        let avPlayer: AVPlayer
        let view = PlayerView()
        let controller: AVPictureInPictureController
        // wantsStart is a start asked for that has not begun.
        var wantsStart = false
        var starting = false
        var possible: NSKeyValueObservation?
        var restoring: ((Bool) -> Void)?

        init?(player: Int, _ p: AVPlayer) {
            self.player = player
            avPlayer = p
            view.playerLayer.player = p
            guard let c = AVPictureInPictureController(playerLayer: view.playerLayer) else { return nil }
            controller = c
        }
    }

    private var videos: [Int: Video] = [:]

    override init() {
        super.init()
        // iOS pauses a player whose layer shows as the app goes to the
        // background: one not in picture in picture lets go of the layer,
        // so that the layer does not pause it.
        let center = NotificationCenter.default
        center.addObserver(forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main) { [weak self] _ in
            guard let self else { return }
            for v in videos.values where !v.starting && !v.controller.isPictureInPictureActive {
                v.view.playerLayer.player = nil
            }
        }
        center.addObserver(forName: UIApplication.willEnterForegroundNotification, object: nil, queue: .main) { [weak self] _ in
            guard let self else { return }
            for v in videos.values { v.view.playerLayer.player = v.avPlayer }
        }
    }

    func set(_ c: PictureInPictureCall, in surface: SurfaceWindow) {
        guard AVPictureInPictureController.isPictureInPictureSupported(),
              let ptr = UnsafeRawPointer(bitPattern: c.player) else { return }
        let v: Video
        if let old = videos[c.player] {
            v = old
        } else {
            guard let new = Video(player: c.player, Unmanaged<AVPlayer>.fromOpaque(ptr).takeUnretainedValue()) else { return }
            v = new
            videos[c.player] = v
            v.view.isUserInteractionEnabled = false
            v.view.layer.zPosition = -2
            v.controller.delegate = self
            v.possible = v.controller.observe(\.isPictureInPicturePossible) { [weak self, weak v] c, _ in
                guard let v, v.wantsStart, c.isPictureInPicturePossible else { return }
                // AVKit tells while it still changes its status.
                DispatchQueue.main.async { [weak self, weak v] in
                    if let self, let v { start(v) }
                }
            }
            // Picture in picture keeps the sound only under .playback.
            try? AVAudioSession.sharedInstance().setCategory(.playback, mode: .moviePlayback)
        }
        if v.view.superview !== surface {
            surface.insertSubview(v.view, at: 0)
        }
        let frame = CGRect(x: c.x, y: c.y, width: c.width, height: c.height)
        v.view.frame = frame.isEmpty ? surface.bounds : frame
        // Set again on every frame of a scroll, it would make AVKit update its status each time.
        if v.controller.canStartPictureInPictureAutomaticallyFromInline != c.auto {
            v.controller.canStartPictureInPictureAutomaticallyFromInline = c.auto
        }
    }

    func release(_ player: Int) {
        guard let v = videos.removeValue(forKey: player) else { return }
        v.possible = nil
        v.controller.delegate = nil
        v.restoring?(false)
        if v.controller.isPictureInPictureActive {
            v.controller.stopPictureInPicture()
            Go.send(Event.pictureInPictureChanged(player: player, active: false))
        }
        v.view.removeFromSuperview()
        v.view.playerLayer.player = nil
    }

    func toggle(_ player: Int) {
        guard let v = videos[player] else { return }
        if v.controller.isPictureInPictureActive {
            v.controller.stopPictureInPicture()
        } else {
            v.wantsStart = true
            start(v)
        }
    }

    // start starts picture in picture once it is possible. For a moment
    // after the controller is made, AVKit says it is possible while its
    // status still forbids it, and a start then fails without a word or a
    // delegate call: it tries again until one begins, for a second.
    private func start(_ v: Video, tries: Int = 10) {
        let c = v.controller
        guard videos[v.player] === v, v.wantsStart, !v.starting, !c.isPictureInPictureActive,
              c.isPictureInPicturePossible else { return }
        c.startPictureInPicture()
        guard tries > 1 else { return }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self, weak v] in
            if let self, let v { start(v, tries: tries - 1) }
        }
    }

    func restored(_ player: Int) {
        guard let v = videos[player], let done = v.restoring else { return }
        v.restoring = nil
        done(true)
    }

    private func player(of c: AVPictureInPictureController) -> Int? {
        videos.values.first { $0.controller === c }?.player
    }

    func pictureInPictureControllerWillStartPictureInPicture(_ c: AVPictureInPictureController) {
        guard let p = player(of: c), let v = videos[p] else { return }
        v.starting = true
        v.wantsStart = false
    }

    func pictureInPictureControllerDidStartPictureInPicture(_ c: AVPictureInPictureController) {
        guard let p = player(of: c) else { return }
        videos[p]?.starting = false
        Go.send(Event.pictureInPictureChanged(player: p, active: true))
    }

    func pictureInPictureControllerDidStopPictureInPicture(_ c: AVPictureInPictureController) {
        if let p = player(of: c) { Go.send(Event.pictureInPictureChanged(player: p, active: false)) }
    }

    func pictureInPictureController(_ c: AVPictureInPictureController, failedToStartPictureInPictureWithError error: Error) {
        NSLog("MyGo: picture in picture failed to start: %@", error.localizedDescription)
        guard let p = player(of: c), let v = videos[p] else { return }
        v.starting = false
        v.wantsStart = false
        if UIApplication.shared.applicationState == .background { v.view.playerLayer.player = nil }
    }

    func pictureInPictureController(_ c: AVPictureInPictureController,
                                    restoreUserInterfaceForPictureInPictureStopWithCompletionHandler done: @escaping (Bool) -> Void) {
        guard let p = player(of: c), let v = videos[p] else { return done(true) }
        v.restoring?(true)
        v.restoring = done
        Go.send(Event.pictureInPictureRestore(player: p))
        // The system waits on it: a frame that never comes must not hold it.
        DispatchQueue.main.asyncAfter(deadline: .now() + 1) { [weak self] in self?.restored(p) }
    }
}
