import Foundation
import StoreKit

final class PurchasesPlugin: MyGoPlugin {
    private var updates: Task<Void, Never>?
    /// What the store told before Go listens: it tells of the purchases never
    /// finished only once, as the app launches.
    private var waiting: [[String: Any]] = []
    private var listening = false

    init() {
        updates = Task { @MainActor [weak self] in
            for await result in Transaction.updates {
                guard let self else { return }
                guard case .verified(let t) = result else { continue }
                guard Self.gives(t) else {
                    await t.finish()
                    continue
                }
                let p = Self.encode(t, result)
                if self.listening {
                    PluginHost.emit("purchases", "purchase", p)
                } else {
                    self.waiting.append(p)
                }
            }
        }
    }

    /// Whether the user has something for a transaction: the store tells of
    /// refunds, and of subscriptions that ended since or moved to a higher
    /// level, as it does of purchases.
    private static func gives(_ t: Transaction) -> Bool {
        t.revocationDate == nil && !t.isUpgraded && (t.expirationDate ?? .distantFuture) > Date()
    }

    private static func encode(_ t: Transaction, _ result: VerificationResult<Transaction>) -> [String: Any] {
        ["productId": t.productID, "token": result.jwsRepresentation, "pending": false, "finished": false]
    }

    /// The transaction a token is of, as the payload of the JWS names it.
    private static func transactionID(_ token: String) -> UInt64? {
        let parts = token.components(separatedBy: ".")
        guard parts.count == 3 else { return nil }
        var payload = parts[1].replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        payload += String(repeating: "=", count: (4 - payload.count % 4) % 4)
        guard let d = Data(base64Encoded: payload),
              let o = try? JSONSerialization.jsonObject(with: d) as? [String: Any],
              let id = o["transactionId"] as? String else { return nil }
        return UInt64(id)
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        Task { @MainActor in
            do {
                switch method {
                case "listen":
                    self.listening = true
                    for p in self.waiting { PluginHost.emit("purchases", "purchase", p) }
                    self.waiting = []
                    reply(.success(nil))
                case "products":
                    let list = try await Product.products(for: args["ids"] as? [String] ?? [])
                    reply(.success(["products": list.map { p -> [String: Any] in
                        ["id": p.id, "title": p.displayName, "description": p.description, "price": p.displayPrice,
                         "priceMicros": Int64((p.price as NSDecimalNumber).doubleValue * 1_000_000),
                         "currency": p.priceFormatStyle.currencyCode, "subscription": p.subscription != nil]
                    }]))
                case "buy":
                    guard let p = try await Product.products(for: [args["id"] as? String ?? ""]).first else {
                        return reply(.failure(PluginFailure("NoProduct", "no such product")))
                    }
                    switch try await p.purchase() {
                    case .success(let result):
                        guard case .verified(let t) = result else {
                            return reply(.failure(PluginFailure("Unverified", "the store's signature does not verify")))
                        }
                        reply(.success(Self.encode(t, result)))
                    case .pending:
                        reply(.success(["productId": p.id, "token": "", "pending": true, "finished": false]))
                    case .userCancelled:
                        reply(.failure(PluginFailure("Canceled")))
                    @unknown default:
                        reply(.failure(PluginFailure("Failed", "the store answered something unknown")))
                    }
                case "finish":
                    // By its transaction: a subscription may have renewed since.
                    if let id = Self.transactionID(args["token"] as? String ?? "") {
                        for await result in Transaction.unfinished where result.unsafePayloadValue.id == id {
                            await result.unsafePayloadValue.finish()
                        }
                    }
                    reply(.success(nil))
                case "restore":
                    try? await AppStore.sync()
                    var out: [[String: Any]] = []
                    for await result in Transaction.currentEntitlements {
                        if case .verified(let t) = result {
                            out.append(["productId": t.productID, "token": result.jwsRepresentation, "pending": false, "finished": true])
                        }
                    }
                    reply(.success(["purchases": out]))
                default:
                    reply(.failure(PluginFailure("NoMethod", method)))
                }
            } catch {
                reply(.failure(PluginFailure("Failed", error.localizedDescription)))
            }
        }
    }
}
