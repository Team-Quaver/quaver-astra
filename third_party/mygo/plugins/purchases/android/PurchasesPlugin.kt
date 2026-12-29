package dev.mygo

import android.os.Handler
import android.os.Looper
import com.android.billingclient.api.AcknowledgePurchaseParams
import com.android.billingclient.api.BillingClient
import com.android.billingclient.api.BillingClientStateListener
import com.android.billingclient.api.BillingFlowParams
import com.android.billingclient.api.BillingResult
import com.android.billingclient.api.ConsumeParams
import com.android.billingclient.api.PendingPurchasesParams
import com.android.billingclient.api.ProductDetails
import com.android.billingclient.api.Purchase
import com.android.billingclient.api.PurchasesUpdatedListener
import com.android.billingclient.api.QueryProductDetailsParams
import com.android.billingclient.api.QueryPurchasesParams
import java.util.concurrent.ConcurrentHashMap
import org.json.JSONArray
import org.json.JSONObject

class PurchasesPlugin : MyGoPlugin {
    private var buying: PluginReply? = null
    private val details = HashMap<String, ProductDetails>()
    private val main = Handler(Looper.getMainLooper())
    /** The calls that wait for the connection to the store, on the UI thread. */
    private val connecting = ArrayList<(BillingResult) -> Unit>()
    /** The tokens of the paid purchases Go was told, by Buy or as an event. */
    private val told = ConcurrentHashMap.newKeySet<String>()

    private val updated = PurchasesUpdatedListener { r, list ->
        val reply = buying
        buying = null
        when {
            r.responseCode == BillingClient.BillingResponseCode.USER_CANCELED -> reply?.failure(PluginFailure("Canceled"))
            r.responseCode != BillingClient.BillingResponseCode.OK -> reply?.failure(PluginFailure("Failed", r.debugMessage))
            else -> list?.forEachIndexed { i, p ->
                if (p.purchaseState == Purchase.PurchaseState.PURCHASED) told.add(p.purchaseToken)
                if (i == 0 && reply != null) reply.success(encode(p)) else PluginHost.emit("purchases", "purchase", encode(p))
            }
        }
    }

    private val client: BillingClient by lazy {
        BillingClient.newBuilder(PluginHost.context).setListener(updated)
            .enablePendingPurchases(PendingPurchasesParams.newBuilder().enableOneTimeProducts().build()).build()
    }

    private fun encode(p: Purchase) = JSONObject().put("productId", p.products.firstOrNull() ?: "").put("token", p.purchaseToken)
        .put("pending", p.purchaseState == Purchase.PurchaseState.PENDING).put("finished", p.isAcknowledged)

    private fun ready(reply: PluginReply, then: () -> Unit) {
        if (client.isReady) return then()
        connecting.add { r ->
            if (r.responseCode == BillingClient.BillingResponseCode.OK) then() else reply.failure(PluginFailure("Failed", r.debugMessage))
        }
        // The client refuses to connect again while it does.
        if (connecting.size > 1) return
        client.startConnection(object : BillingClientStateListener {
            override fun onBillingServiceDisconnected() = connected(BillingResult.newBuilder()
                .setResponseCode(BillingClient.BillingResponseCode.SERVICE_DISCONNECTED).setDebugMessage("the store disconnected").build())
            override fun onBillingSetupFinished(r: BillingResult) = connected(r)
        })
    }

    private fun connected(r: BillingResult) {
        main.post {
            val calls = connecting.toList()
            connecting.clear()
            for (c in calls) c(r)
        }
    }

    /** What the user has, finished or not. */
    private fun owned(done: (List<Purchase>) -> Unit) {
        val q = { type: String, then: (List<Purchase>) -> Unit ->
            client.queryPurchasesAsync(QueryPurchasesParams.newBuilder().setProductType(type).build()) { _, list -> then(list) }
        }
        q(BillingClient.ProductType.INAPP) { once -> q(BillingClient.ProductType.SUBS) { subs -> done(once + subs) } }
    }

    private fun query(ids: List<String>, type: String, done: (List<ProductDetails>) -> Unit) {
        val params = QueryProductDetailsParams.newBuilder().setProductList(ids.map {
            QueryProductDetailsParams.Product.newBuilder().setProductId(it).setProductType(type).build()
        }).build()
        client.queryProductDetailsAsync(params) { _, list -> done(list) }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) = ready(reply) {
        when (method) {
            // What was paid for and never finished, as when the app ended first,
            // or a payment went through while it was closed: Play tells of it
            // only when asked.
            "listen" -> owned { list ->
                for (p in list) {
                    if (p.purchaseState == Purchase.PurchaseState.PURCHASED && !p.isAcknowledged && told.add(p.purchaseToken)) {
                        PluginHost.emit("purchases", "purchase", encode(p))
                    }
                }
                reply.success(null)
            }
            "products" -> {
                val a = args.optJSONArray("ids") ?: JSONArray()
                val ids = List(a.length()) { a.getString(it) }
                query(ids, BillingClient.ProductType.INAPP) { one ->
                    query(ids, BillingClient.ProductType.SUBS) { subs ->
                        val out = JSONArray()
                        for (d in one + subs) {
                            details[d.productId] = d
                            val once = d.oneTimePurchaseOfferDetails
                            val sub = d.subscriptionOfferDetails?.firstOrNull()?.pricingPhases?.pricingPhaseList?.lastOrNull()
                            out.put(JSONObject().put("id", d.productId).put("title", d.name).put("description", d.description)
                                .put("price", once?.formattedPrice ?: sub?.formattedPrice ?: "")
                                .put("priceMicros", once?.priceAmountMicros ?: sub?.priceAmountMicros ?: 0)
                                .put("currency", once?.priceCurrencyCode ?: sub?.priceCurrencyCode ?: "")
                                .put("subscription", sub != null))
                        }
                        reply.success(JSONObject().put("products", out))
                    }
                }
            }
            "buy" -> {
                val a = PluginHost.activity
                val d = details[args.optString("id")]
                if (a == null || d == null) {
                    reply.failure(PluginFailure("NoProduct", "ask for its product first"))
                    return@ready
                }
                val offer = BillingFlowParams.ProductDetailsParams.newBuilder().setProductDetails(d)
                d.subscriptionOfferDetails?.firstOrNull()?.let { offer.setOfferToken(it.offerToken) }
                buying = reply
                client.launchBillingFlow(a, BillingFlowParams.newBuilder().setProductDetailsParamsList(listOf(offer.build())).build())
            }
            "finish" -> {
                val token = args.optString("token")
                if (args.optBoolean("consumable")) {
                    client.consumeAsync(ConsumeParams.newBuilder().setPurchaseToken(token).build()) { r, _ ->
                        if (r.responseCode == BillingClient.BillingResponseCode.OK) reply.success(null) else reply.failure(PluginFailure("Failed", r.debugMessage))
                    }
                } else {
                    client.acknowledgePurchase(AcknowledgePurchaseParams.newBuilder().setPurchaseToken(token).build()) { r ->
                        if (r.responseCode == BillingClient.BillingResponseCode.OK) reply.success(null) else reply.failure(PluginFailure("Failed", r.debugMessage))
                    }
                }
            }
            "restore" -> owned { list ->
                reply.success(JSONObject().put("purchases", JSONArray(list.map { encode(it) })))
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
