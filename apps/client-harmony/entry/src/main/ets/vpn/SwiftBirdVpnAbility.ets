import { VpnExtensionAbility, vpnExtension } from '@kit.NetworkKit';
import { Want } from '@kit.AbilityKit';
import { hilog } from '@kit.PerformanceAnalysisKit';
import libswiftbirdVpn from 'libswiftbird_vpn.so';

const DOMAIN = 0x5B01;
const TAG = 'SwiftBirdVpnAbility';

/**
 * HarmonyOS NEXT (API 12+) VpnExtensionAbility.
 * Establishes system TUN interface and hands tunFd + in-memory decrypted sing-box JSON
 * directly to C++ N-API -> libbox.so without persisting plaintext configs on disk.
 */
export default class SwiftBirdVpnAbility extends VpnExtensionAbility {
  private vpnConn: vpnExtension.VpnConnection | undefined = undefined;
  private tunFd: number = -1;

  async onCreate(want: Want): Promise<void> {
    hilog.info(DOMAIN, TAG, 'SwiftBirdVpnAbility onCreate');
    const configJson = (want.parameters?.['config_json'] as string) ?? '';
    if (!configJson) {
      hilog.warn(DOMAIN, TAG, 'Missing in-memory config_json; aborting tunnel start');
      return;
    }

    try {
      this.vpnConn = vpnExtension.createVpnConnection(this.context);
      const config: vpnExtension.VpnConfig = {
        addresses: [
          {
            address: { address: '172.19.0.1', family: 1 },
            prefixLength: 30,
          },
        ],
        dnsAddresses: ['172.19.0.2'],
        mtu: 1500,
        isBlocking: false,
        disallowedApplications: ['com.hfdq.swiftbird'],
      };

      this.tunFd = await this.vpnConn.create(config);
      hilog.info(DOMAIN, TAG, 'TUN established fd=%{public}d', this.tunFd);

      const started = libswiftbirdVpn.startService(this.tunFd, configJson);
      hilog.info(DOMAIN, TAG, 'libbox N-API startService=%{public}s', String(started));
    } catch (err) {
      hilog.error(DOMAIN, TAG, 'Failed to establish HarmonyOS VPN: %{public}s', JSON.stringify(err));
    }
  }

  async onDestroy(): Promise<void> {
    hilog.info(DOMAIN, TAG, 'SwiftBirdVpnAbility onDestroy');
    try {
      libswiftbirdVpn.stopService();
      if (this.vpnConn) {
        await this.vpnConn.destroy();
      }
    } catch (err) {
      hilog.warn(DOMAIN, TAG, 'Cleanup warning: %{public}s', JSON.stringify(err));
    } finally {
      this.tunFd = -1;
      this.vpnConn = undefined;
    }
  }
}
