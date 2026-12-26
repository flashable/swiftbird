import Cocoa
import FlutterMacOS

class MainFlutterWindow: NSWindow {
  override func awakeFromNib() {
    let flutterViewController = FlutterViewController()
    self.contentViewController = flutterViewController

    // Match Windows desktop fixed compact window geometry & brand chrome.
    let fixedSize = NSSize(width: 400, height: 816)
    self.setContentSize(fixedSize)
    self.minSize = fixedSize
    self.maxSize = fixedSize
    self.styleMask.remove(.resizable)
    self.title = "飞羽加速 SwiftBird"
    self.titlebarAppearsTransparent = true
    self.backgroundColor = NSColor(srgbRed: 0.043, green: 0.067, blue: 0.114, alpha: 1.0)
    self.center()

    let channel = FlutterMethodChannel(
      name: "com.swiftbird.vpn/native",
      binaryMessenger: flutterViewController.engine.binaryMessenger
    )
    channel.setMethodCallHandler { call, result in
      switch call.method {
      case "getAppInfo":
        let info = Bundle.main.infoDictionary
        let name = (info?["CFBundleShortVersionString"] as? String) ?? "1.0.4"
        let rawCode = (info?["CFBundleVersion"] as? String) ?? "104"
        let code = Int(rawCode) ?? 104
        result([
          "version_name": name,
          "version_code": code,
        ])
      case "getDeviceModel":
        let name = Host.current().localizedName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        result(name.isEmpty ? "Mac" : name)
      case "openExternalUrl":
        let args = call.arguments as? [String: Any]
        let rawUrl = (args?["url"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !rawUrl.isEmpty, let url = URL(string: rawUrl) else {
          result(false)
          return
        }
        result(NSWorkspace.shared.open(url))
      default:
        result(FlutterMethodNotImplemented)
      }
    }

    RegisterGeneratedPlugins(registry: flutterViewController)

    super.awakeFromNib()
  }
}
