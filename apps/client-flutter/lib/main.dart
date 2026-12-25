import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'ui/home_screen.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  final prefs = await SharedPreferences.getInstance();
  final savedDark = prefs.getBool('sb_theme_dark') ?? true;
  runApp(SwiftBirdApp(initialDark: savedDark));
}

class SwiftBirdApp extends StatefulWidget {
  final bool initialDark;
  const SwiftBirdApp({super.key, this.initialDark = true});

  @override
  State<SwiftBirdApp> createState() => _SwiftBirdAppState();
}

ThemeData _buildSwiftBirdTheme(Brightness brightness) {
  final isDark = brightness == Brightness.dark;
  const accent = Color(0xFF00C8FF);
  final surface = isDark ? const Color(0xFF10192B) : Colors.white;
  final scaffoldBg = isDark ? const Color(0xFF090F1A) : const Color(0xFFF3F6FB);
  final cardBg = isDark ? const Color(0xFF142036) : const Color(0xFFF8FAFC);
  final inputBg = isDark ? const Color(0xFF0C1524) : const Color(0xFFF1F5F9);
  final border = isDark ? const Color(0xFF24344E) : const Color(0xFFDCE5F0);

  final colorScheme = ColorScheme.fromSeed(
    seedColor: accent,
    brightness: brightness,
    primary: accent,
    surface: surface,
  );

  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: colorScheme,
    scaffoldBackgroundColor: scaffoldBg,
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      modalBackgroundColor: surface,
      modalBarrierColor: Colors.black.withValues(alpha: isDark ? 0.62 : 0.42),
      elevation: 0,
      showDragHandle: true,
      dragHandleColor: isDark ? const Color(0xFF364969) : const Color(0xFFCBD5E1),
      dragHandleSize: const Size(40, 4),
      constraints: const BoxConstraints(maxWidth: 520),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(20),
        side: BorderSide(color: border),
      ),
      titleTextStyle: TextStyle(
        fontSize: 17,
        fontWeight: FontWeight.w700,
        color: isDark ? Colors.white : const Color(0xFF0F172A),
      ),
      contentTextStyle: TextStyle(
        fontSize: 13.5,
        height: 1.55,
        color: isDark ? const Color(0xFFCBD5E1) : const Color(0xFF475569),
      ),
    ),
    cardTheme: CardThemeData(
      color: cardBg,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 10),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: border),
      ),
    ),
    dividerTheme: DividerThemeData(
      color: border,
      thickness: 1,
      space: 20,
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: inputBg,
      isDense: true,
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      hintStyle: TextStyle(
        fontSize: 13,
        color: isDark ? const Color(0xFF64748B) : const Color(0xFF94A3B8),
      ),
      labelStyle: TextStyle(
        fontSize: 13,
        color: isDark ? const Color(0xFF94A3B8) : const Color(0xFF64748B),
      ),
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide(color: border),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide(color: border),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: const BorderSide(color: accent, width: 1.4),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        elevation: 0,
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
        side: BorderSide(color: border),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: const TextStyle(fontSize: 13, fontWeight: FontWeight.w500),
      ),
    ),
    chipTheme: ChipThemeData(
      backgroundColor: cardBg,
      selectedColor: accent.withValues(alpha: isDark ? 0.2 : 0.14),
      side: BorderSide(color: border),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
      labelStyle: TextStyle(
        fontSize: 12.5,
        color: isDark ? const Color(0xFFE2E8F0) : const Color(0xFF1E293B),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      backgroundColor: isDark ? const Color(0xFF1E293B) : const Color(0xFF0F172A),
      contentTextStyle: const TextStyle(color: Colors.white, fontSize: 13),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
      elevation: 4,
    ),
    listTileTheme: ListTileThemeData(
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 2),
      iconColor: isDark ? const Color(0xFF94A3B8) : const Color(0xFF64748B),
    ),
  );
}

class _SwiftBirdAppState extends State<SwiftBirdApp> {
  late ThemeMode _themeMode;

  @override
  void initState() {
    super.initState();
    _themeMode = widget.initialDark ? ThemeMode.dark : ThemeMode.light;
  }

  Future<void> _toggleTheme() async {
    final nextDark = _themeMode != ThemeMode.dark;
    setState(() {
      _themeMode = nextDark ? ThemeMode.dark : ThemeMode.light;
    });
    final prefs = await SharedPreferences.getInstance();
    await prefs.setBool('sb_theme_dark', nextDark);
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: '飞羽加速',
      debugShowCheckedModeBanner: false,
      themeMode: _themeMode,
      theme: _buildSwiftBirdTheme(Brightness.light),
      darkTheme: _buildSwiftBirdTheme(Brightness.dark),
      home: HomeScreen(
        isDark: _themeMode == ThemeMode.dark,
        onToggleTheme: _toggleTheme,
      ),
    );
  }
}
