#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include "flutter_window.h"
#include "utils.h"

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);

  flutter::DartProject project(L"data");

  std::vector<std::string> command_line_arguments =
      GetCommandLineArguments();

  project.set_dart_entrypoint_arguments(std::move(command_line_arguments));

  // Prevent duplicate tray icons when launching while already minimized to tray.
  HANDLE single_mutex =
      ::CreateMutexW(nullptr, TRUE, L"SwiftBirdVPN_SingleInstance_Mutex");
  if (single_mutex != nullptr && ::GetLastError() == ERROR_ALREADY_EXISTS) {
    HWND existing = ::FindWindowW(nullptr, L"\u98DE\u7FBD\u52A0\u901F SwiftBird");
    if (existing != nullptr) {
      ::ShowWindow(existing, ::IsIconic(existing) ? SW_RESTORE : SW_SHOW);
      ::SetForegroundWindow(existing);
    }
    ::CloseHandle(single_mutex);
    return EXIT_SUCCESS;
  }

  FlutterWindow window(project);
  Win32Window::Point origin(80, 60);
  Win32Window::Size size(400, 816);
  if (!window.Create(L"\u98DE\u7FBD\u52A0\u901F SwiftBird", origin, size)) {
    if (single_mutex != nullptr) ::CloseHandle(single_mutex);
    return EXIT_FAILURE;
  }
  window.SetQuitOnClose(false);

  ::MSG msg;
  while (::GetMessage(&msg, nullptr, 0, 0)) {
    ::TranslateMessage(&msg);
    ::DispatchMessage(&msg);
  }

  if (single_mutex != nullptr) {
    ::CloseHandle(single_mutex);
  }
  ::CoUninitialize();
  return EXIT_SUCCESS;
}
