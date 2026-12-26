# Keep SwiftBird app entrypoints & VpnService
-keep class com.swiftbird.swiftbird_client.** { *; }

# Keep hev-socks5-tunnel JNI native bridge
-keep class hev.htproxy.** { *; }
-keepclasseswithmembernames class * {
    native <methods>;
}

# Keep Flutter engine & generated plugins
-keep class io.flutter.app.** { *; }
-keep class io.flutter.plugin.** { *; }
-keep class io.flutter.plugins.** { *; }
-keep class io.flutter.util.** { *; }
-keep class io.flutter.view.** { *; }
-keep class io.flutter.** { *; }
-keep class com.github.dart_lang.jni.** { *; }
-dontwarn io.flutter.embedding.**
-dontwarn org.slf4j.**
-dontwarn javax.annotation.**
