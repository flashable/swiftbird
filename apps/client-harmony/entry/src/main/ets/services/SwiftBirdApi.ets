import { http } from '@kit.NetworkKit';

export interface HarmonyNode {
  node_uid: string;
  name: string;
  country_code: string;
  health_score: number;
  load_percent: number;
  scene_tags: string[];
}

export interface HarmonySubscription {
  plan_name: string;
  max_devices: number;
  traffic_quota_bytes: number;
  traffic_used_bytes: number;
  expire_at: string;
  status: string;
}

export class SwiftBirdHarmonyApi {
  private endpoints: string[];
  private activeIdx: number = 0;
  private token: string = '';

  constructor(endpoints: string[]) {
    this.endpoints = endpoints.map((e) => e.replace(/\/+$/, ''));
  }

  setToken(token: string): void {
    this.token = token;
  }

  private async request(method: http.RequestMethod, path: string, body?: object): Promise<Record<string, Object>> {
    let lastError: Error = new Error('Network error');
    for (let i = 0; i < this.endpoints.length; i++) {
      const idx = (this.activeIdx + i) % this.endpoints.length;
      const url = `${this.endpoints[idx]}${path}`;
      const client = http.createHttp();
      try {
        const headers: Record<string, string> = { 'Content-Type': 'application/json' };
        if (this.token) {
          headers['Authorization'] = `Bearer ${this.token}`;
        }
        const resp = await client.request(url, {
          method,
          header: headers,
          extraData: body ? JSON.stringify(body) : undefined,
          connectTimeout: 8000,
          readTimeout: 8000,
        });
        this.activeIdx = idx;
        const parsed = resp.result ? (JSON.parse(String(resp.result)) as Record<string, Object>) : {};
        if (resp.responseCode < 200 || resp.responseCode >= 300) {
          throw new Error(String(parsed['error'] ?? `HTTP ${resp.responseCode}`));
        }
        return parsed;
      } catch (e) {
        lastError = e as Error;
      } finally {
        client.destroy();
      }
    }
    throw lastError;
  }

  async guestAuth(deviceUid: string, deviceName: string): Promise<Record<string, Object>> {
    const res = await this.request(http.RequestMethod.POST, '/api/v1/auth/guest', {
      device_uid: deviceUid,
      platform: 'harmony',
      device_name: deviceName,
      app_version: '1.0.0',
    });
    this.token = String(res['token'] ?? '');
    return res;
  }

  async listNodes(): Promise<HarmonyNode[]> {
    const res = await this.request(http.RequestMethod.GET, '/api/v1/nodes');
    return (res['nodes'] as HarmonyNode[]) ?? [];
  }

  async redeemCode(code: string): Promise<Record<string, Object>> {
    return this.request(http.RequestMethod.POST, '/api/v1/redeem', { code });
  }

  async acquireConnection(
    nodeUid: string,
    routingMode: string,
    deviceUid: string,
    clientEphemeralPub: string
  ): Promise<Record<string, Object>> {
    return this.request(http.RequestMethod.POST, '/api/v1/connect/acquire', {
      node_uid: nodeUid,
      routing_mode: routingMode,
      proxy_mode: 'tun',
      device_uid: deviceUid,
      device_name: 'HarmonyOS-NEXT',
      platform: 'harmony',
      client_ephemeral_pub: clientEphemeralPub,
    });
  }

  async disconnect(deviceUid: string): Promise<void> {
    await this.request(http.RequestMethod.POST, '/api/v1/connect/disconnect', {
      device_uid: deviceUid,
    });
  }
}
