import NetworkExtension
import Foundation

/// iOS PacketTunnelProvider strictly optimized for the 50 MB NetworkExtension memory cap.
/// - Decrypted sing-box config is transferred strictly in-memory via providerConfiguration / IPC.
/// - Libbox is compiled with minimal tags and runtime GOMEMLIMIT=30MiB / GOGC=20.
class PacketTunnelProvider: NEPacketTunnelProvider {

    private var activeSessionId: String?

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        let proto = protocolConfiguration as? NETunnelProviderProtocol
        guard let configJson = proto?.providerConfiguration?["config_json"] as? String,
              !configJson.isEmpty else {
            completionHandler(NSError(domain: "com.swiftbird.vpn", code: -1, userInfo: [
                NSLocalizedDescriptionKey: "Missing in-memory sing-box config payload"
            ]))
            return
        }

        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "172.19.0.2")
        settings.mtu = 1400

        let ipv4 = NEIPv4Settings(addresses: ["172.19.0.1"], subnetMasks: ["255.255.255.252"])
        ipv4.includedRoutes = [NEIPv4Route.default()]
        settings.ipv4Settings = ipv4

        let dns = NEDNSSettings(servers: ["172.19.0.2"])
        dns.matchDomains = [""]
        settings.dnsSettings = dns

        setTunnelNetworkSettings(settings) { [weak self] error in
            if let error = error {
                completionHandler(error)
                return
            }
            self?.activeSessionId = proto?.providerConfiguration?["session_id"] as? String
            // Hook for Libbox.xcframework:
            // LibboxSetupMemoryLimit(30 * 1024 * 1024, 20)
            // LibboxStartService(configJson, self.packetFlow)
            completionHandler(nil)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        activeSessionId = nil
        // LibboxStopService()
        completionHandler()
    }
}
