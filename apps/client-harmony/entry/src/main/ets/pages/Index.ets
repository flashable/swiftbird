import { vpnExtension } from '@kit.NetworkKit';
import { common } from '@kit.AbilityKit';
import { HarmonyNode, SwiftBirdHarmonyApi } from '../services/SwiftBirdApi';

@Entry
@Component
struct Index {
  @State connected: boolean = false;
  @State connecting: boolean = false;
  @State routingMode: string = 'smart';
  @State selectedNodeName: string = '自动选择线路';
  @State selectedNodeUid: string = 'auto';
  @State statusTip: string = '点击开启连接';
  @State planName: string = '24 小时试用';
  @State nodes: HarmonyNode[] = [];
  @State redeemInput: string = '';

  private api: SwiftBirdHarmonyApi = new SwiftBirdHarmonyApi([
    'http://127.0.0.1:8080',
    'https://api.swiftbird.example',
  ]);
  private deviceUid: string = 'hm_next_device_001';

  async aboutToAppear(): Promise<void> {
    try {
      const auth = await this.api.guestAuth(this.deviceUid, 'HarmonyOS-NEXT');
      const user = auth['user'] as Record<string, Object>;
      const sub = user?.['subscription'] as Record<string, Object>;
      if (sub?.['plan_name']) {
        this.planName = String(sub['plan_name']);
      }
      this.nodes = await this.api.listNodes();
    } catch {
      this.statusTip = '未连接控制面（请确认 API 地址可达）';
    }
  }

  private async toggleVpn(): Promise<void> {
    const ctx = getContext(this) as common.UIAbilityContext;
    if (this.connected) {
      await vpnExtension.stopVpnExtensionAbility({
        bundleName: 'com.hfdq.swiftbird',
        abilityName: 'SwiftBirdVpnAbility',
      });
      await this.api.disconnect(this.deviceUid).catch(() => {});
      this.connected = false;
      this.statusTip = '已断开';
      return;
    }

    this.connecting = true;
    this.statusTip = '正在连接...';
    try {
      // Production: generate ephemeral X25519 key via @kit.CryptoArchitectureKit & open envelope in memory
      await vpnExtension.startVpnExtensionAbility({
        bundleName: 'com.hfdq.swiftbird',
        abilityName: 'SwiftBirdVpnAbility',
        parameters: {
          'config_json': '{"log":{"level":"warn"},"inbounds":[{"type":"tun","tag":"tun-in"}]}',
        },
      });
      this.connected = true;
      this.statusTip = `已加速保护 · ${this.selectedNodeName}`;
    } catch (e) {
      this.statusTip = `启动失败：${String(e)}`;
    } finally {
      this.connecting = false;
    }
  }

  build() {
    Column({ space: 14 }) {
      // Header
      Row() {
        Column() {
          Text('飞羽加速')
            .fontSize(18)
            .fontWeight(FontWeight.Bold)
            .fontColor('#EAF1FB')
          Text('HarmonyOS')
            .fontSize(11)
            .fontColor('#8EA0BC')
        }
        .alignItems(HorizontalAlign.Start)

        Blank()
        Text(this.planName)
          .fontSize(11)
          .fontColor('#00D1FF')
          .padding({ left: 10, right: 10, top: 4, bottom: 4 })
          .backgroundColor('#13243B')
          .borderRadius(12)
      }
      .width('100%')

      Blank()

      // Hero One-Click Connect Ring
      Button({ type: ButtonType.Circle }) {
        Column({ space: 6 }) {
          Text(this.connecting ? '连接中' : (this.connected ? '已连接' : '点击连接'))
            .fontSize(18)
            .fontWeight(FontWeight.Bold)
            .fontColor('#FFFFFF')
          Text(this.connected ? '点击断开' : '未连接')
            .fontSize(11)
            .fontColor('#D6E4F7')
        }
      }
      .width(164)
      .height(164)
      .backgroundColor(this.connected ? '#00B8D9' : '#162238')
      .borderWidth(2)
      .borderColor(this.connected ? '#00D1FF' : '#253652')
      .onClick(() => {
        void this.toggleVpn();
      })

      Text(this.statusTip)
        .fontSize(12)
        .fontColor('#93A7C4')
        .textAlign(TextAlign.Center)

      Blank()

      // Home Mode Switcher: 智能分流 / 全局模式
      Row({ space: 8 }) {
        Button('智能分流')
          .layoutWeight(1)
          .backgroundColor(this.routingMode === 'smart' ? '#00C4F0' : '#162238')
          .onClick(() => { this.routingMode = 'smart'; })
        Button('全局模式')
          .layoutWeight(1)
          .backgroundColor(this.routingMode === 'global' ? '#00C4F0' : '#162238')
          .onClick(() => { this.routingMode = 'global'; })
      }
      .width('100%')

      // Node Picker Card
      Row() {
        Column({ space: 2 }) {
          Text(this.selectedNodeName)
            .fontSize(14)
            .fontWeight(FontWeight.Medium)
            .fontColor('#EAF1FB')
          Text('点击切换地区')
            .fontSize(11)
            .fontColor('#8EA0BC')
        }
        .alignItems(HorizontalAlign.Start)

        Blank()
        Text('切换 >').fontSize(12).fontColor('#00D1FF')
      }
      .width('100%')
      .padding(14)
      .backgroundColor('#121B2C')
      .borderRadius(14)
      .onClick(() => {
        if (this.nodes.length > 0) {
          const next = this.nodes[0];
          this.selectedNodeUid = next.node_uid;
          this.selectedNodeName = next.name;
        }
      })

      // Quick Redeem Row
      Row({ space: 8 }) {
        TextInput({ placeholder: '输入兑换码', text: this.redeemInput })
          .layoutWeight(1)
          .backgroundColor('#121B2C')
          .fontColor('#EAF1FB')
          .onChange((v) => { this.redeemInput = v; })
        Button('兑换')
          .backgroundColor('#2563EB')
          .onClick(async () => {
            if (!this.redeemInput) return;
            try {
              await this.api.redeemCode(this.redeemInput);
              this.statusTip = '卡密核销成功，会员时长已到账';
              this.redeemInput = '';
            } catch (e) {
              this.statusTip = `兑换失败：${String(e)}`;
            }
          })
      }
      .width('100%')
    }
    .width('100%')
    .height('100%')
    .padding(20)
    .backgroundColor('#090F1A')
    .expandSafeArea([SafeAreaType.SYSTEM], [SafeAreaEdge.TOP, SafeAreaEdge.BOTTOM])
  }
}
