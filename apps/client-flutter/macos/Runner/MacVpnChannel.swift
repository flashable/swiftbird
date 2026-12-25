import Cocoa
import FlutterMacOS
import NetworkExtension
import SystemExtensions

/// macOS Developer-ID System Extension bridge for SwiftBird NetworkExtension TUN tunnel.
final class MacVpnChannel: NSObject, OSSystemExtensionRequestDelegate {
    private var pendingActivation: FlutterResult?

    func register(registrar: FlutterPluginRegistrar) {
        let channel = FlutterMethodChannel(name: "com.swiftbird.vpn/native", binaryMessenger: registrar.messenger)
        channel.setMethodCallHandler { [weak self] call, result in
            switch call.method {
            case "prepareVpn":
                self?.activateSystemExtension(result: result)
            case "startVpn":
                result(true)
            case "stopVpn":
                result(true)
            default:
                result(FlutterMethodNotImplemented)
            }
        }
    }

    private func activateSystemExtension(result: @escaping FlutterResult) {
        pendingActivation = result
        let req = OSSystemExtensionRequest.activationRequest(
            forExtensionWithIdentifier: "com.hfdq.swiftbird.PacketTunnelSysExt",
            queue: .main
        )
        req.delegate = self
        OSSystemExtensionManager.shared.submitRequest(req)
    }

    func request(_ request: OSSystemExtensionRequest, actionForReplacingExtension existing: OSSystemExtensionProperties, withExtension ext: OSSystemExtensionProperties) -> OSSystemExtensionRequest.ReplacementAction {
        return .replace
    }

    func requestNeedsUserApproval(_ request: OSSystemExtensionRequest) {}

    func request(_ request: OSSystemExtensionRequest, didFinishWithResult result: OSSystemExtensionRequest.Result) {
        pendingActivation?(result == .completed || result == .willCompleteAfterReboot)
        pendingActivation = nil
    }

    func request(_ request: OSSystemExtensionRequest, didFailWithError error: Error) {
        pendingActivation?(FlutterError(code: "SYSEXT_ERR", message: error.localizedDescription, details: nil))
        pendingActivation = nil
    }
}
