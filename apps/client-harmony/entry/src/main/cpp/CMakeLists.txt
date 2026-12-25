cmake_minimum_required(VERSION 3.16)
project(swiftbird_vpn)

set(NATIVERENDER_ROOT_PATH ${CMAKE_CURRENT_SOURCE_DIR})
include_directories(${NATIVERENDER_ROOT_PATH})

add_library(swiftbird_vpn SHARED libbox_napi.cpp)
target_link_libraries(swiftbird_vpn PUBLIC libace_napi.z.so libhilog_ndk.z.so)
