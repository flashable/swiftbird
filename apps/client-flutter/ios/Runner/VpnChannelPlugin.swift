import CoreTelephony
import Flutter
import NetworkExtension
import StoreKit
import UIKit

/// Bridges Flutter MethodChannel("com.swiftbird.vpn/native") to NETunnelProviderManager, URLSession, and StoreKit 2 on iOS.
final class VpnChannelPlugin: NSObject, FlutterPlugin {
    static let extensionBundleId = "com.hfdq.swiftbird.PacketTunnelExtension"
    static let appGroupId = "group.com.hfdq.swiftbird"

    private let channel: FlutterMethodChannel
    private let cellularData = CTCellularData()

    init(channel: FlutterMethodChannel) {
        self.channel = channel
        super.init()
        cellularData.cellularDataRestrictionDidUpdateNotifier = { [weak self] state in
            if state == .notRestricted {
                DispatchQueue.main.async {
                    self?.channel.invokeMethod("onNetworkPermissionGranted", arguments: nil)
                }
            }
        }
        Self.warmupNetworkPermission()
    }

    static func register(with registrar: FlutterPluginRegistrar) {
        let channel = FlutterMethodChannel(
            name: "com.swiftbird.vpn/native",
            binaryMessenger: registrar.messenger()
        )
        let instance = VpnChannelPlugin(channel: channel)
        registrar.addMethodCallDelegate(instance, channel: channel)
    }

    /// Triggers iOS native networking (Settings registration + CH/A wireless data permission prompt) via URLSession.
    private static func warmupNetworkPermission() {
        guard let url = URL(string: "http://43.131.56.208:8088/api/v1/bootstrap") else { return }
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 6)
        req.httpMethod = "GET"
        URLSession.shared.dataTask(with: req) { _, _, _ in }.resume()
    }

    func handle(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
        switch call.method {
        case "getAppInfo":
            let info = Bundle.main.infoDictionary
            let name = (info?["CFBundleShortVersionString"] as? String) ?? "1.0.11"
            let rawCode = (info?["CFBundleVersion"] as? String) ?? "111"
            result([
                "version_name": name,
                "version_code": Int(rawCode) ?? 111,
                "arch": "arm64",
            ])
        case "getDeviceModel":
            result(UIDevice.current.name)
        case "prepareVpn":
            result(true)
        case "getVpnStatus":
            NETunnelProviderManager.loadAllFromPreferences { managers, _ in
                let active = managers?.contains {
                    ($0.protocolConfiguration as? NETunnelProviderProtocol)?.providerBundleIdentifier == Self.extensionBundleId
                        && $0.connection.status == .connected
                } ?? false
                result([
                    "running": active,
                    "platform": "ios",
                ])
            }
        case "startVpn":
            guard let args = call.arguments as? [String: Any],
                  let configJson = args["config_json"] as? String else {
                result(FlutterError(code: "BAD_ARGS", message: "config_json required", details: nil))
                return
            }
            let sessionId = args["session_id"] as? String ?? ""
            startPacketTunnel(configJson: configJson, sessionId: sessionId, result: result)
        case "stopVpn":
            stopPacketTunnel(result: result)
        case "openExternalUrl":
            guard let args = call.arguments as? [String: Any],
                  let rawUrl = (args["url"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !rawUrl.isEmpty,
                  let url = URL(string: rawUrl),
                  let scheme = url.scheme?.lowercased(),
                  (scheme == "http" || scheme == "https") else {
                result(false)
                return
            }
            DispatchQueue.main.async {
                UIApplication.shared.open(url, options: [:]) { ok in
                    result(ok)
                }
            }
        case "httpRequest":
            performHttpRequest(call: call, result: result)
        case "purchaseAppleProduct":
            guard let args = call.arguments as? [String: Any],
                  let productId = args["product_id"] as? String else {
                result(FlutterError(code: "BAD_ARGS", message: "product_id required", details: nil))
                return
            }
            if #available(iOS 15.0, *) {
                Task {
                    await purchaseStoreKit2(productId: productId, result: result)
                }
            } else {
                result(FlutterError(code: "UNSUPPORTED", message: "StoreKit 2 requires iOS 15+", details: nil))
            }
        default:
            result(FlutterMethodNotImplemented)
        }
    }

    private func performHttpRequest(call: FlutterMethodCall, result: @escaping FlutterResult) {
        guard let args = call.arguments as? [String: Any],
              let rawUrl = args["url"] as? String,
              let url = URL(string: rawUrl) else {
            result(FlutterError(code: "BAD_ARGS", message: "Valid url required", details: nil))
            return
        }
        let method = ((args["method"] as? String) ?? "GET").uppercased()
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 12)
        req.httpMethod = method
        if let headers = args["headers"] as? [String: String] {
            for (k, v) in headers {
                req.setValue(v, forHTTPHeaderField: k)
            }
        }
        if let bodyStr = args["body"] as? String, !bodyStr.isEmpty {
            req.httpBody = bodyStr.data(using: .utf8)
        }
        URLSession.shared.dataTask(with: req) { data, response, error in
            DispatchQueue.main.async {
                if let error = error as NSError? {
                    result(FlutterError(
                        code: "HTTP_ERR",
                        message: "\(error.domain)(\(error.code)): \(error.localizedDescription)",
                        details: nil
                    ))
                    return
                }
                let statusCode = (response as? HTTPURLResponse)?.statusCode ?? 0
                let body = data.flatMap { String(data: $0, encoding: .utf8) } ?? ""
                result([
                    "status_code": statusCode,
                    "body": body,
                ])
            }
        }.resume()
    }

    private func startPacketTunnel(configJson: String, sessionId: String, result: @escaping FlutterResult) {
        NETunnelProviderManager.loadAllFromPreferences { managers, error in
            if let error = error {
                result(FlutterError(code: "NE_LOAD", message: error.localizedDescription, details: nil))
                return
            }
            let existing = managers?.first {
                ($0.protocolConfiguration as? NETunnelProviderProtocol)?.providerBundleIdentifier == Self.extensionBundleId
            }
            let manager = existing ?? NETunnelProviderManager()
            let proto = NETunnelProviderProtocol()
            proto.providerBundleIdentifier = Self.extensionBundleId
            proto.serverAddress = "SwiftBird Edge"
            proto.providerConfiguration = [
                "config_json": configJson,
                "session_id": sessionId,
            ]
            manager.protocolConfiguration = proto
            manager.localizedDescription = "飞羽加速 SwiftBird"
            manager.isEnabled = true

            manager.saveToPreferences { saveErr in
                if let saveErr = saveErr {
                    result(FlutterError(code: "NE_SAVE", message: saveErr.localizedDescription, details: nil))
                    return
                }
                manager.loadFromPreferences { loadErr in
                    if let loadErr = loadErr {
                        result(FlutterError(code: "NE_RELOAD", message: loadErr.localizedDescription, details: nil))
                        return
                    }
                    do {
                        try manager.connection.startVPNTunnel()
                        result(true)
                    } catch {
                        result(FlutterError(code: "NE_START", message: error.localizedDescription, details: nil))
                    }
                }
            }
        }
    }

    private func stopPacketTunnel(result: @escaping FlutterResult) {
        NETunnelProviderManager.loadAllFromPreferences { managers, _ in
            managers?.forEach { manager in
                if (manager.protocolConfiguration as? NETunnelProviderProtocol)?.providerBundleIdentifier == Self.extensionBundleId {
                    manager.connection.stopVPNTunnel()
                }
            }
            result(true)
        }
    }

    @available(iOS 15.0, *)
    private func purchaseStoreKit2(productId: String, result: @escaping FlutterResult) async {
        do {
            let products = try await Product.products(for: [productId])
            guard let product = products.first else {
                result(FlutterError(code: "NO_PRODUCT", message: "Product not found in App Store Connect", details: nil))
                return
            }
            let purchaseResult = try await product.purchase()
            switch purchaseResult {
            case .success(let verification):
                let tx = try verification.payloadValue
                let jws = verification.jwsRepresentation
                await tx.finish()
                result([
                    "transaction_id": String(tx.id),
                    "signed_payload": jws,
                    "product_id": tx.productID,
                ])
            case .userCancelled:
                result(FlutterError(code: "CANCELLED", message: "User cancelled purchase", details: nil))
            case .pending:
                result(["status": "pending"])
            @unknown default:
                result(FlutterError(code: "UNKNOWN", message: "Unknown StoreKit state", details: nil))
            }
        } catch {
            result(FlutterError(code: "STOREKIT_ERR", message: error.localizedDescription, details: nil))
        }
    }
}
