import 'package:flutter_test/flutter_test.dart';

import 'package:swiftbird_client/main.dart';

void main() {
  testWidgets('SwiftBird immersive home renders mode switch and core controls',
      (WidgetTester tester) async {
    await tester.pumpWidget(const SwiftBirdApp());
    expect(find.text('飞羽加速'), findsOneWidget);
    expect(find.text('智能分流'), findsOneWidget);
    expect(find.text('全局模式'), findsOneWidget);
    expect(find.text('自动选择线路'), findsOneWidget);
    expect(find.text('续费'), findsOneWidget);

    // Tap 全局模式 toggle and verify no error
    await tester.tap(find.text('全局模式'));
    await tester.pump();
    expect(find.text('全局模式'), findsOneWidget);
  });
}
