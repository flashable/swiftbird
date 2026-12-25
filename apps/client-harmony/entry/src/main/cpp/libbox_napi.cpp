#include "napi/native_api.h"
#include <atomic>
#include <string>

// HarmonyOS NEXT C++ N-API bridge into OHOS-NDK compiled Go libbox.so.
// Passes tunFd and decrypted sing-box JSON strictly in memory without disk persistence.
namespace {
std::atomic<bool> g_running{false};
std::atomic<int32_t> g_tun_fd{-1};
}

static napi_value StartService(napi_env env, napi_callback_info info) {
    size_t argc = 2;
    napi_value args[2] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    int32_t tunFd = -1;
    napi_get_value_int32(env, args[0], &tunFd);

    size_t cfgLen = 0;
    napi_get_value_string_utf8(env, args[1], nullptr, 0, &cfgLen);
    std::string configJson(cfgLen, '\0');
    napi_get_value_string_utf8(env, args[1], configJson.data(), cfgLen + 1, &cfgLen);

    bool ok = (tunFd >= 0 && !configJson.empty());
    if (ok) {
        g_tun_fd.store(tunFd);
        g_running.store(true);
        // Hook for c-shared libbox.so:
        // LibboxStartOHOS(tunFd, configJson.c_str());
    }

    napi_value result;
    napi_get_boolean(env, ok, &result);
    return result;
}

static napi_value StopService(napi_env env, napi_callback_info info) {
    g_running.store(false);
    g_tun_fd.store(-1);
    // LibboxStopOHOS();
    napi_value result;
    napi_get_boolean(env, true, &result);
    return result;
}

static napi_value GetStatus(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_get_boolean(env, g_running.load(), &result);
    return result;
}

EXTERN_C_START
static napi_value Init(napi_env env, napi_value exports) {
    napi_property_descriptor desc[] = {
        {"startService", nullptr, StartService, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"stopService", nullptr, StopService, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"getStatus", nullptr, GetStatus, nullptr, nullptr, nullptr, napi_default, nullptr},
    };
    napi_define_properties(env, exports, sizeof(desc) / sizeof(desc[0]), desc);
    return exports;
}
EXTERN_C_END

static napi_module g_module = {
    .nm_version = 1,
    .nm_flags = 0,
    .nm_filename = nullptr,
    .nm_register_func = Init,
    .nm_modname = "swiftbird_vpn",
    .nm_priv = nullptr,
    .reserved = {0},
};

extern "C" __attribute__((constructor)) void RegisterSwiftBirdVpnModule(void) {
    napi_module_register(&g_module);
}
