import 'package:flutter/material.dart';

/// Official SwiftBird (飞羽加速) "Fold Wing" geometric brand mark (Proposal A).
class SwiftBirdLogo extends StatelessWidget {
  final double size;
  final double borderRadius;

  const SwiftBirdLogo({
    super.key,
    this.size = 36,
    this.borderRadius = 10,
  });

  @override
  Widget build(BuildContext context) {
    return ClipRRect(
      borderRadius: BorderRadius.circular(borderRadius),
      child: SizedBox(
        width: size,
        height: size,
        child: CustomPaint(
          painter: _FoldWingLogoPainter(),
        ),
      ),
    );
  }
}

class _FoldWingLogoPainter extends CustomPainter {
  @override
  void paint(Canvas canvas, Size size) {
    final sx = size.width / 128.0;
    final sy = size.height / 128.0;
    canvas.save();
    canvas.scale(sx, sy);

    // Deep navy squircle ground
    final bgRect = const Rect.fromLTWH(0, 0, 128, 128);
    final bgPaint = Paint()
      ..shader = const LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [Color(0xFF13223D), Color(0xFF080F1E)],
      ).createShader(bgRect);
    canvas.drawRect(bgRect, bgPaint);

    // Lower secondary wing
    final botPath = Path()
      ..moveTo(38, 96)
      ..cubicTo(54, 78, 74, 66, 102, 58)
      ..cubicTo(88, 78, 68, 92, 46, 100)
      ..cubicTo(42, 101, 39, 99, 38, 96)
      ..close();
    final botPaint = Paint()
      ..shader = const LinearGradient(
        begin: Alignment.bottomLeft,
        end: Alignment.topRight,
        colors: [Color(0xFF1D4ED8), Color(0xFF06B6D4)],
      ).createShader(const Rect.fromLTRB(38, 58, 102, 101));
    canvas.drawPath(botPath, botPaint);

    // Upper primary flight feather
    final topPath = Path()
      ..moveTo(24, 84)
      ..cubicTo(38, 56, 64, 32, 104, 24)
      ..cubicTo(92, 48, 74, 66, 44, 78)
      ..cubicTo(36, 81, 29, 83, 24, 84)
      ..close();
    final topPaint = Paint()
      ..shader = const LinearGradient(
        begin: Alignment.bottomLeft,
        end: Alignment.topRight,
        colors: [Color(0xFF2563EB), Color(0xFF00C8F5), Color(0xFF7CEBFF)],
        stops: [0.0, 0.55, 1.0],
      ).createShader(const Rect.fromLTRB(24, 24, 104, 84));
    canvas.drawPath(topPath, topPaint);

    // Leading-edge highlight
    final hlPath = Path()
      ..moveTo(34, 74)
      ..cubicTo(49, 53, 71, 36, 99, 27)
      ..cubicTo(77, 42, 56, 58, 34, 74)
      ..close();
    canvas.drawPath(
      hlPath,
      Paint()..color = const Color(0xB3E0F9FF),
    );

    canvas.restore();
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}
