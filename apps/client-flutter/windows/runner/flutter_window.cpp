#include "flutter_window.h"

#include <dwmapi.h>
#include <shellapi.h>
#include <flutter/standard_method_codec.h>

#include <cstdint>
#include <optional>
#include <string>
#include <variant>

#include "flutter/generated_plugin_registrant.h"
#include "resource.h"

namespace {

#ifndef DWMWA_USE_IMMERSIVE_DARK_MODE
#define DWMWA_USE_IMMERSIVE_DARK_MODE 20
#endif
#ifndef DWMWA_BORDER_COLOR
#define DWMWA_BORDER_COLOR 34
#endif
#ifndef DWMWA_CAPTION_COLOR
#define DWMWA_CAPTION_COLOR 35
#endif
#ifndef DWMWA_TEXT_COLOR
#define DWMWA_TEXT_COLOR 36
#endif

COLORREF RgbToColorRef(int64_t rgb) {
  const BYTE r = static_cast<BYTE>((rgb >> 16) & 0xFF);
  const BYTE g = static_cast<BYTE>((rgb >> 8) & 0xFF);
  const BYTE b = static_cast<BYTE>(rgb & 0xFF);
  return RGB(r, g, b);
}

void ApplyTitleBarTheme(HWND hwnd, bool is_dark, COLORREF caption_color,
                        COLORREF text_color) {
  if (hwnd == nullptr) {
    return;
  }
  const BOOL dark = is_dark ? TRUE : FALSE;
  DwmSetWindowAttribute(hwnd, DWMWA_USE_IMMERSIVE_DARK_MODE, &dark,
                        sizeof(dark));
  DwmSetWindowAttribute(hwnd, DWMWA_CAPTION_COLOR, &caption_color,
                        sizeof(caption_color));
  DwmSetWindowAttribute(hwnd, DWMWA_BORDER_COLOR, &caption_color,
                        sizeof(caption_color));
  DwmSetWindowAttribute(hwnd, DWMWA_TEXT_COLOR, &text_color,
                        sizeof(text_color));
}

constexpr UINT kTrayIconId = 1;
constexpr UINT kTrayCallbackMsg = WM_APP + 1;
constexpr UINT kFinishExitMsg = WM_APP + 2;
constexpr UINT_PTR kQuitTimerId = 9001;
constexpr UINT kMenuShowId = 1001;
constexpr UINT kMenuExitId = 1002;

std::wstring Utf16FromUtf8(const std::string& utf8) {
  if (utf8.empty()) {
    return L"";
  }
  const int needed = MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(),
                                         static_cast<int>(utf8.size()),
                                         nullptr, 0);
  if (needed <= 0) {
    return L"";
  }
  std::wstring out(static_cast<size_t>(needed), L'\0');
  MultiByteToWideChar(CP_UTF8, 0, utf8.c_str(), static_cast<int>(utf8.size()),
                      out.data(), needed);
  return out;
}

class GracefulExitResult
    : public flutter::MethodResult<flutter::EncodableValue> {
 public:
  explicit GracefulExitResult(HWND hwnd) : hwnd_(hwnd) {}

 protected:
  void SuccessInternal(const flutter::EncodableValue* /*result*/) override {
    if (hwnd_ != nullptr) {
      PostMessageW(hwnd_, kFinishExitMsg, 0, 0);
    }
  }
  void ErrorInternal(const std::string& /*error_code*/,
                     const std::string& /*error_message*/,
                     const flutter::EncodableValue* /*error_details*/) override {
    if (hwnd_ != nullptr) {
      PostMessageW(hwnd_, kFinishExitMsg, 0, 0);
    }
  }
  void NotImplementedInternal() override {
    if (hwnd_ != nullptr) {
      PostMessageW(hwnd_, kFinishExitMsg, 0, 0);
    }
  }

 private:
  HWND hwnd_;
};

}  // namespace

FlutterWindow::FlutterWindow(const flutter::DartProject& project)
    : project_(project) {
  taskbar_created_msg_ = RegisterWindowMessageW(L"TaskbarCreated");
}

FlutterWindow::~FlutterWindow() {}

bool FlutterWindow::OnCreate() {
  if (!Win32Window::OnCreate()) {
    return false;
  }

  RECT frame = GetClientArea();
  flutter_controller_ = std::make_unique<flutter::FlutterViewController>(
      frame.right - frame.left, frame.bottom - frame.top, project_);
  if (!flutter_controller_->engine() || !flutter_controller_->view()) {
    return false;
  }
  RegisterPlugins(flutter_controller_->engine());
  SetChildContent(flutter_controller_->view()->GetNativeWindow());
  // Match dark theme top backdrop (#10213A) immediately on startup (zero white bar flash).
  ApplyTitleBarTheme(GetHandle(), true, RGB(0x10, 0x21, 0x3A),
                     RGB(0xF1, 0xF5, 0xF9));
  SetupNativeChannel();
  AddTrayIcon();

  flutter_controller_->engine()->SetNextFrameCallback([&]() {
    this->Show();
  });

  flutter_controller_->ForceRedraw();
  return true;
}

void FlutterWindow::SetupNativeChannel() {
  native_channel_ =
      std::make_unique<flutter::MethodChannel<flutter::EncodableValue>>(
          flutter_controller_->engine()->messenger(),
          "com.swiftbird.vpn/native",
          &flutter::StandardMethodCodec::GetInstance());

  HWND hwnd = GetHandle();
  native_channel_->SetMethodCallHandler(
      [hwnd](const flutter::MethodCall<flutter::EncodableValue>& call,
             std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>>
                 result) {
        if (call.method_name() == "setTitleBarTheme") {
          bool is_dark = true;
          int64_t bg_rgb = 0x10213A;
          int64_t text_rgb = 0xF1F5F9;
          if (const auto* args =
                  std::get_if<flutter::EncodableMap>(call.arguments())) {
            auto read_int = [&](const char* key, int64_t fallback) -> int64_t {
              const auto it = args->find(flutter::EncodableValue(key));
              if (it == args->end()) return fallback;
              if (const auto* v32 = std::get_if<int32_t>(&it->second)) {
                return *v32;
              }
              if (const auto* v64 = std::get_if<int64_t>(&it->second)) {
                return *v64;
              }
              return fallback;
            };
            const auto dit = args->find(flutter::EncodableValue("is_dark"));
            if (dit != args->end()) {
              if (const auto* b = std::get_if<bool>(&dit->second)) {
                is_dark = *b;
              }
            }
            bg_rgb = read_int("bg_rgb", bg_rgb);
            text_rgb = read_int("text_rgb", text_rgb);
          }
          ApplyTitleBarTheme(hwnd, is_dark, RgbToColorRef(bg_rgb),
                             RgbToColorRef(text_rgb));
          result->Success(flutter::EncodableValue(true));
          return;
        }
        if (call.method_name() == "openExternalUrl") {
          bool opened = false;
          if (const auto* args =
                  std::get_if<flutter::EncodableMap>(call.arguments())) {
            const auto it = args->find(flutter::EncodableValue("url"));
            if (it != args->end()) {
              if (const auto* url = std::get_if<std::string>(&it->second)) {
                const std::wstring wurl = Utf16FromUtf8(*url);
                if (!wurl.empty()) {
                  const HINSTANCE res = ShellExecuteW(
                      nullptr, L"open", wurl.c_str(), nullptr, nullptr,
                      SW_SHOWNORMAL);
                  opened = reinterpret_cast<intptr_t>(res) > 32;
                }
              }
            }
          }
          result->Success(flutter::EncodableValue(opened));
          return;
        }
        result->NotImplemented();
      });
}

void FlutterWindow::AddTrayIcon() {
  HWND hwnd = GetHandle();
  if (hwnd == nullptr || tray_added_) {
    return;
  }
  NOTIFYICONDATAW nid = {};
  nid.cbSize = sizeof(NOTIFYICONDATAW);
  nid.hWnd = hwnd;
  nid.uID = kTrayIconId;
  nid.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
  nid.uCallbackMessage = kTrayCallbackMsg;
  nid.hIcon = static_cast<HICON>(
      LoadImageW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(IDI_APP_ICON),
                 IMAGE_ICON, GetSystemMetrics(SM_CXSMICON),
                 GetSystemMetrics(SM_CYSMICON), LR_DEFAULTCOLOR));
  if (nid.hIcon == nullptr) {
    nid.hIcon = LoadIconW(nullptr, IDI_APPLICATION);
  }
  wcsncpy_s(nid.szTip, L"\u98DE\u7FBD\u52A0\u901F SwiftBird", _TRUNCATE);
  if (Shell_NotifyIconW(NIM_ADD, &nid)) {
    tray_added_ = true;
  }
}

void FlutterWindow::RemoveTrayIcon() {
  if (!tray_added_) {
    return;
  }
  HWND hwnd = GetHandle();
  if (hwnd != nullptr) {
    NOTIFYICONDATAW nid = {};
    nid.cbSize = sizeof(NOTIFYICONDATAW);
    nid.hWnd = hwnd;
    nid.uID = kTrayIconId;
    Shell_NotifyIconW(NIM_DELETE, &nid);
  }
  tray_added_ = false;
}

void FlutterWindow::ShowFromTray() {
  HWND hwnd = GetHandle();
  if (hwnd == nullptr) {
    return;
  }
  ShowWindow(hwnd, IsIconic(hwnd) ? SW_RESTORE : SW_SHOW);
  SetForegroundWindow(hwnd);
}

void FlutterWindow::ShowTrayMenu() {
  HWND hwnd = GetHandle();
  if (hwnd == nullptr) {
    return;
  }
  HMENU menu = CreatePopupMenu();
  if (menu == nullptr) {
    return;
  }
  AppendMenuW(menu, MF_STRING, kMenuShowId, L"\u663E\u793A\u4E3B\u7A97\u53E3");
  AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
  AppendMenuW(menu, MF_STRING, kMenuExitId,
              L"\u9000\u51FA\u98DE\u7FBD\u52A0\u901F");

  POINT pt = {};
  GetCursorPos(&pt);
  SetForegroundWindow(hwnd);
  const UINT cmd = TrackPopupMenu(
      menu, TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON | TPM_BOTTOMALIGN,
      pt.x, pt.y, 0, hwnd, nullptr);
  PostMessageW(hwnd, WM_NULL, 0, 0);
  DestroyMenu(menu);

  if (cmd == kMenuShowId) {
    ShowFromTray();
  } else if (cmd == kMenuExitId) {
    RequestGracefulExit();
  }
}

void FlutterWindow::RequestGracefulExit() {
  if (quitting_) {
    return;
  }
  quitting_ = true;
  RemoveTrayIcon();
  HWND hwnd = GetHandle();
  if (hwnd == nullptr) {
    PostQuitMessage(0);
    return;
  }
  // Give Dart up to 1.5s to stop tunnel & restore system proxy before forcing exit.
  SetTimer(hwnd, kQuitTimerId, 1500, nullptr);
  if (native_channel_) {
    native_channel_->InvokeMethod(
        "onTrayExit", nullptr, std::make_unique<GracefulExitResult>(hwnd));
  } else {
    PostMessageW(hwnd, kFinishExitMsg, 0, 0);
  }
}

void FlutterWindow::OnDestroy() {
  HWND hwnd = GetHandle();
  if (hwnd != nullptr) {
    KillTimer(hwnd, kQuitTimerId);
  }
  RemoveTrayIcon();
  native_channel_ = nullptr;
  if (flutter_controller_) {
    flutter_controller_ = nullptr;
  }
  if (quitting_) {
    PostQuitMessage(0);
  }
  Win32Window::OnDestroy();
}

LRESULT
FlutterWindow::MessageHandler(HWND hwnd, UINT const message,
                              WPARAM const wparam,
                              LPARAM const lparam) noexcept {
  if (flutter_controller_) {
    std::optional<LRESULT> result =
        flutter_controller_->HandleTopLevelWindowProc(hwnd, message, wparam,
                                                      lparam);
    if (result) {
      return *result;
    }
  }

  if (taskbar_created_msg_ != 0 && message == taskbar_created_msg_) {
    tray_added_ = false;
    AddTrayIcon();
    return 0;
  }

  switch (message) {
    case WM_CLOSE:
      if (!quitting_ && tray_added_) {
        ShowWindow(hwnd, SW_HIDE);
        return 0;
      }
      break;
    case kTrayCallbackMsg:
      if (lparam == WM_LBUTTONUP || lparam == WM_LBUTTONDBLCLK) {
        ShowFromTray();
        return 0;
      }
      if (lparam == WM_RBUTTONUP || lparam == WM_CONTEXTMENU) {
        ShowTrayMenu();
        return 0;
      }
      break;
    case WM_QUERYENDSESSION:
      return TRUE;
    case WM_ENDSESSION:
      if (wparam) {
        quitting_ = true;
        SetQuitOnClose(true);
        RemoveTrayIcon();
        DestroyWindow(hwnd);
      }
      return 0;
    case kFinishExitMsg:
      KillTimer(hwnd, kQuitTimerId);
      SetQuitOnClose(true);
      DestroyWindow(hwnd);
      return 0;
    case WM_TIMER:
      if (wparam == kQuitTimerId) {
        KillTimer(hwnd, kQuitTimerId);
        SetQuitOnClose(true);
        DestroyWindow(hwnd);
        return 0;
      }
      break;
    case WM_FONTCHANGE:
      if (flutter_controller_) {
        flutter_controller_->engine()->ReloadSystemFonts();
      }
      break;
  }

  return Win32Window::MessageHandler(hwnd, message, wparam, lparam);
}
