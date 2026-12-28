import Foundation
import Libbox
import Network
import NetworkExtension

/// iOS NEPacketTunnelProvider backed by SagerNet/sing-box experimental/libbox (v1.14.11).
/// Strictly respects the iOS 50 MB NetworkExtension RAM ceiling via LibboxSetupOptions.oomMemoryLimit.
final class PacketTunnelProvider: NEPacketTunnelProvider {
    private static let appGroupId = "group.com.hfdq.swiftbird"

    private var commandServer: LibboxCommandServer?
    private var activeSessionId: String?

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        let proto = protocolConfiguration as? NETunnelProviderProtocol
        guard let configJson = proto?.providerConfiguration?["config_json"] as? String,
              !configJson.isEmpty else {
            completionHandler(makeError(-1, "Missing in-memory sing-box config payload"))
            return
        }
        activeSessionId = proto?.providerConfiguration?["session_id"] as? String

        let baseDir = FileManager.default
            .containerURL(forSecurityApplicationGroupIdentifier: Self.appGroupId)
            ?? FileManager.default.temporaryDirectory
        let workDir = baseDir.appendingPathComponent("swiftbird-work", isDirectory: true)
        let tempDir = baseDir.appendingPathComponent("swiftbird-tmp", isDirectory: true)
        try? FileManager.default.createDirectory(at: workDir, withIntermediateDirectories: true)
        try? FileManager.default.createDirectory(at: tempDir, withIntermediateDirectories: true)

        let setupOpts = LibboxSetupOptions()
        setupOpts.basePath = baseDir.path
        setupOpts.workingPath = workDir.path
        setupOpts.tempPath = tempDir.path
        setupOpts.logMaxLines = 200
        setupOpts.oomKillerEnabled = true
        setupOpts.oomMemoryLimit = 32 * 1024 * 1024

        var setupErr: NSError?
        LibboxSetup(setupOpts, &setupErr)
        if let setupErr = setupErr {
            completionHandler(setupErr)
            return
        }

        let handler = TunnelCommandHandler(provider: self)
        let platform = TunnelPlatformInterface(provider: self)

        var serverErr: NSError?
        guard let server = LibboxNewCommandServer(handler, platform, &serverErr), serverErr == nil else {
            completionHandler(serverErr ?? makeError(-2, "Failed to initialize LibboxCommandServer"))
            return
        }
        commandServer = server

        do {
            try server.start()
            try server.startOrReloadService(configJson, options: LibboxOverrideOptions())
            completionHandler(nil)
        } catch {
            try? server.closeService()
            server.close()
            commandServer = nil
            completionHandler(error)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        activeSessionId = nil
        if let server = commandServer {
            try? server.closeService()
            server.close()
            commandServer = nil
        }
        completionHandler()
    }

    override func sleep(completionHandler: @escaping () -> Void) {
        commandServer?.pause()
        completionHandler()
    }

    override func wake() {
        commandServer?.wake()
    }

    fileprivate func reloadOrStopService() {
        cancelTunnelWithError(nil)
    }

    private func makeError(_ code: Int, _ message: String) -> NSError {
        NSError(domain: "com.hfdq.swiftbird.vpn", code: code, userInfo: [
            NSLocalizedDescriptionKey: message,
        ])
    }
}

private final class TunnelCommandHandler: NSObject, LibboxCommandServerHandlerProtocol {
    weak var provider: PacketTunnelProvider?

    init(provider: PacketTunnelProvider) {
        self.provider = provider
    }

    func serviceStop() throws {
        provider?.reloadOrStopService()
    }

    func serviceReload() throws {}

    func getSystemProxyStatus() throws -> LibboxSystemProxyStatus {
        LibboxSystemProxyStatus()
    }

    func setSystemProxyEnabled(_ enabled: Bool) throws {}

    func triggerNativeCrash() throws {}

    func writeDebugMessage(_ message: String?) {
        #if DEBUG
        if let msg = message {
            NSLog("[SwiftBird][Libbox] %@", msg)
        }
        #endif
    }

    func connectSSHAgent(_ ret0_: UnsafeMutablePointer<Int32>?) throws {
        throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -10, userInfo: [
            NSLocalizedDescriptionKey: "SSH agent not supported on iOS",
        ])
    }
}

private final class TunnelPlatformInterface: NSObject, LibboxPlatformInterfaceProtocol {
    weak var provider: PacketTunnelProvider?
    private var nwMonitor: NWPathMonitor?
    private var monitorQueue = DispatchQueue(label: "com.hfdq.swiftbird.pathmonitor")
    private var interfaceName = ""

    init(provider: PacketTunnelProvider) {
        self.provider = provider
    }

    func localDNSTransport() -> (any LibboxLocalDNSTransportProtocol)? {
        nil
    }

    func usePlatformAutoDetectControl() -> Bool {
        false
    }

    func autoDetectControl(_ fd: Int32) throws {}

    func openTun(_ options: (any LibboxTunOptionsProtocol)?, ret0_: UnsafeMutablePointer<Int32>?) throws {
        guard let provider = provider, let options = options else {
            throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -20, userInfo: [
                NSLocalizedDescriptionKey: "Missing PacketTunnelProvider or TunOptions",
            ])
        }

        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "172.19.0.2")
        let mtu = options.getMTU()
        settings.mtu = NSNumber(value: mtu > 0 ? mtu : 1400)

        var ipv4Addresses: [String] = []
        var ipv4Masks: [String] = []
        if let it = options.getInet4Address() {
            while it.hasNext() {
                if let prefix = it.next() {
                    ipv4Addresses.append(prefix.address())
                    ipv4Masks.append(prefix.mask())
                }
            }
        }
        if ipv4Addresses.isEmpty {
            ipv4Addresses = ["172.19.0.1"]
            ipv4Masks = ["255.255.255.252"]
        }
        let ipv4 = NEIPv4Settings(addresses: ipv4Addresses, subnetMasks: ipv4Masks)

        if options.getAutoRoute() {
            var includedRoutes: [NEIPv4Route] = []
            if let it = options.getInet4RouteAddress() {
                while it.hasNext() {
                    if let p = it.next() {
                        includedRoutes.append(NEIPv4Route(destinationAddress: p.address(), subnetMask: p.mask()))
                    }
                }
            }
            ipv4.includedRoutes = includedRoutes.isEmpty ? [NEIPv4Route.default()] : includedRoutes

            var excludedRoutes: [NEIPv4Route] = []
            if let it = options.getInet4RouteExcludeAddress() {
                while it.hasNext() {
                    if let p = it.next() {
                        excludedRoutes.append(NEIPv4Route(destinationAddress: p.address(), subnetMask: p.mask()))
                    }
                }
            }
            if !excludedRoutes.isEmpty {
                ipv4.excludedRoutes = excludedRoutes
            }
        }
        settings.ipv4Settings = ipv4

        var ipv6Addresses: [String] = []
        var ipv6Prefixes: [NSNumber] = []
        if let it = options.getInet6Address() {
            while it.hasNext() {
                if let prefix = it.next() {
                    ipv6Addresses.append(prefix.address())
                    ipv6Prefixes.append(NSNumber(value: prefix.prefix()))
                }
            }
        }
        if !ipv6Addresses.isEmpty {
            let ipv6 = NEIPv6Settings(addresses: ipv6Addresses, networkPrefixLengths: ipv6Prefixes)
            ipv6.includedRoutes = [NEIPv6Route.default()]
            settings.ipv6Settings = ipv6
        }

        var dnsServers: [String] = []
        if let it = try? options.getDNSServerAddress() {
            while it.hasNext() {
                dnsServers.append(it.next())
            }
        }
        if dnsServers.isEmpty {
            dnsServers = ["172.19.0.2"]
        }
        let dns = NEDNSSettings(servers: dnsServers)
        dns.matchDomains = [""]
        settings.dnsSettings = dns

        let sem = DispatchSemaphore(value: 0)
        var applyErr: Error?
        provider.setTunnelNetworkSettings(settings) { err in
            applyErr = err
            sem.signal()
        }
        sem.wait()

        if let applyErr = applyErr {
            throw applyErr
        }

        let fd = LibboxGetTunnelFileDescriptor()
        if fd < 0 {
            throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -21, userInfo: [
                NSLocalizedDescriptionKey: "Failed to resolve iOS utun file descriptor",
            ])
        }
        ret0_?.pointee = fd
    }

    func findConnectionOwner(
        _ ipProtocol: Int32,
        sourceAddress: String?,
        sourcePort: Int32,
        destinationAddress: String?,
        destinationPort: Int32
    ) throws -> LibboxConnectionOwner {
        throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -22, userInfo: [
            NSLocalizedDescriptionKey: "Connection owner lookup unsupported on iOS",
        ])
    }

    func startDefaultInterfaceMonitor(_ listener: (any LibboxInterfaceUpdateListenerProtocol)?) throws {
        guard let listener = listener else { return }
        let monitor = NWPathMonitor()
        monitor.pathUpdateHandler = { path in
            if path.status == .satisfied, let iface = path.availableInterfaces.first {
                listener.updateDefaultInterface(
                    iface.name,
                    interfaceIndex: Int32(iface.index),
                    isExpensive: path.isExpensive,
                    isConstrained: path.isConstrained
                )
            } else {
                listener.updateDefaultInterface("", interfaceIndex: -1, isExpensive: false, isConstrained: false)
            }
        }
        monitor.start(queue: monitorQueue)
        nwMonitor = monitor
    }

    func closeDefaultInterfaceMonitor(_ listener: (any LibboxInterfaceUpdateListenerProtocol)?) throws {
        nwMonitor?.cancel()
        nwMonitor = nil
    }

    func getInterfaces() throws -> any LibboxNetworkInterfaceIteratorProtocol {
        EmptyNetworkInterfaceIterator()
    }

    func underNetworkExtension() -> Bool {
        true
    }

    func underAppStore() -> Bool {
        true
    }

    func includeAllNetworks() -> Bool {
        false
    }

    func readWIFIState() -> LibboxWIFIState? {
        nil
    }

    func clearDNSCache() {}

    func send(_ notification: LibboxNotification?) throws {}

    func cancelNotification(_ identifier: String?, typeID: Int32) throws {}

    func startNeighborMonitor(_ listener: (any LibboxNeighborUpdateListenerProtocol)?) throws {}

    func closeNeighborMonitor(_ listener: (any LibboxNeighborUpdateListenerProtocol)?) throws {}

    func registerMyInterface(_ name: String?) {
        interfaceName = name ?? ""
    }

    func usePlatformShell() -> Bool {
        false
    }

    func checkPlatformShell() throws {}

    func openShellSession(
        _ user: LibboxPlatformUser?,
        command: String?,
        environ: (any LibboxStringIteratorProtocol)?,
        term: String?,
        rows: Int32,
        cols: Int32
    ) throws -> any LibboxShellSessionProtocol {
        throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -23, userInfo: [
            NSLocalizedDescriptionKey: "Shell unsupported on iOS",
        ])
    }

    func lookupUser(_ username: String?) throws -> LibboxPlatformUser {
        throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -24, userInfo: [
            NSLocalizedDescriptionKey: "LookupUser unsupported on iOS",
        ])
    }

    func lookupSFTPServer(_ error: NSErrorPointer) -> String {
        error?.pointee = NSError(domain: "com.hfdq.swiftbird.vpn", code: -25, userInfo: [
            NSLocalizedDescriptionKey: "SFTP unsupported on iOS",
        ])
        return ""
    }

    func readSystemSSHHostKey(_ error: NSErrorPointer) -> String {
        error?.pointee = NSError(domain: "com.hfdq.swiftbird.vpn", code: -26, userInfo: [
            NSLocalizedDescriptionKey: "SSH host key unsupported on iOS",
        ])
        return ""
    }

    func tailscaleHostname() -> String {
        ""
    }

    func usePlatformBridge() -> Bool {
        false
    }

    func createBridge(_ options: LibboxBridgeOptions?) throws -> any LibboxBridgeSessionProtocol {
        throw NSError(domain: "com.hfdq.swiftbird.vpn", code: -27, userInfo: [
            NSLocalizedDescriptionKey: "Platform bridge unsupported on iOS",
        ])
    }
}

private final class EmptyNetworkInterfaceIterator: NSObject, LibboxNetworkInterfaceIteratorProtocol {
    func hasNext() -> Bool { false }
    func next() -> LibboxNetworkInterface? { nil }
}
