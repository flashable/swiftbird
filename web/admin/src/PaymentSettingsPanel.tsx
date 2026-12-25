import React, { useState } from 'react';
import { ChevronDown, ChevronUp, Copy, Save } from 'lucide-react';
import type { PaymentChannelConfig, PaymentConfig } from '@swiftbird/shared-types';
import type { NotifyFn } from './uiHelpers';

interface Props {
  payment: PaymentConfig;
  setPayment: React.Dispatch<React.SetStateAction<PaymentConfig>>;
  saving: boolean;
  onSave: (e: React.FormEvent) => Promise<void>;
  notify: NotifyFn;
}

export const EMPTY_PAYMENT_CHANNEL: PaymentChannelConfig = {
  enabled: false,
  sandbox: false,
  app_id: '',
  merchant_id: '',
  mch_serial_no: '',
  api_key: '',
  has_api_key: false,
  secret: '',
  has_secret: false,
  private_key: '',
  has_private_key: false,
  public_key: '',
  public_key_id: '',
  issuer_id: '',
  service_account_json: '',
  has_service_account: false,
  gateway_mode: 'direct',
  api_base_url: '',
  return_url: '',
  cancel_url: '',
  h5_domain: '',
  wallet_address: '',
  exchange_rate: 7.2,
  support_app: true,
  support_qr: true,
  configured: false,
  missing_fields: [],
};

export const PAYMENT_CHANNEL_KEYS = ['alipay', 'wechat', 'stripe', 'usdt', 'apple_iap', 'google_play'] as const;

const CHANNEL_TITLES: Record<string, { name: string; desc: string }> = {
  alipay: { name: '支付宝 Alipay（RSA2）', desc: '支持 App 跳转支付（app.pay / wap.pay）与当面付二维码' },
  wechat: { name: '微信支付 v3（RSA2048 + AES-GCM）', desc: '支持 H5/App 跳转与 Native 扫码二维码' },
  stripe: { name: 'Stripe（Checkout Sessions）', desc: '国际信用卡 / Apple Pay / Google Pay' },
  usdt: { name: 'USDT-TRC20', desc: '支持直连 TRON 链自动核账（唯一小数尾数）或 Epusdt 网关' },
  apple_iap: { name: 'Apple IAP（StoreKit 2）', desc: 'App Store 内购与 Server Notifications v2（ES256 JWS）' },
  google_play: { name: 'Google Play Billing（RTDN）', desc: 'Pub/Sub OIDC 回调 + Developer API v2 查单' },
};

export function PaymentSettingsPanel({ payment, setPayment, saving, onSave, notify }: Props) {
  const [expanded, setExpanded] = useState<string | null>('alipay');

  const updateChannel = (key: string, patch: Partial<PaymentChannelConfig>) => {
    setPayment((cur) => ({
      ...cur,
      channels: {
        ...cur.channels,
        [key]: { ...(cur.channels[key] || EMPTY_PAYMENT_CHANNEL), ...patch },
      },
    }));
  };

  const pubBase = (payment.public_base_url || 'https://api.your-domain.com').replace(/\/+$/, '');

  const copyWebhook = async (channel: string) => {
    const url = `${pubBase}/api/v1/webhooks/${channel}`;
    try {
      await navigator.clipboard.writeText(url);
      notify(`已复制：${url}`);
    } catch {
      notify(url);
    }
  };

  return (
    <form onSubmit={onSave} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
      <div className="card" style={{ padding: '14px 16px' }}>
        <div style={{ display: 'flex', alignItems: 'flex-end', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', alignItems: 'flex-end', gap: 16, flexWrap: 'wrap', flex: 1 }}>
            <div className="field" style={{ marginBottom: 0, minWidth: 260, flex: '0 1 360px' }}>
              <label>回调公网域名（各渠道异步通知基地址）</label>
              <input
                value={payment.public_base_url}
                placeholder="https://api.your-domain.com"
                onChange={(e) => setPayment((c) => ({ ...c, public_base_url: e.target.value }))}
              />
            </div>
            <label
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 8,
                height: 36,
                fontSize: 13,
                cursor: payment.sandbox_locked ? 'not-allowed' : 'pointer',
                opacity: payment.sandbox_locked ? 0.55 : 1,
              }}
            >
              <input
                type="checkbox"
                checked={Boolean(payment.sandbox_enabled && !payment.sandbox_locked)}
                disabled={Boolean(payment.sandbox_locked)}
                onChange={(e) => setPayment((c) => ({ ...c, sandbox_enabled: e.target.checked }))}
              />
              启用沙盒测试支付
              {payment.sandbox_locked && <span className="badge badge-warn">生产环境锁定关闭</span>}
            </label>
          </div>
          <button type="submit" className="btn btn-primary" disabled={saving}>
            <Save size={13} /> {saving ? '保存中...' : '保存并立即生效'}
          </button>
        </div>
        <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 8 }}>
          客户端仅展示<strong>已配置完整且已启用</strong>的渠道（配置一个，显示一个）。未配置渠道的 Webhook 回调将被强制拒绝。
        </div>
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
        {PAYMENT_CHANNEL_KEYS.map((key) => {
          const ch = payment.channels[key] || EMPTY_PAYMENT_CHANNEL;
          const meta = CHANNEL_TITLES[key];
          const isOpen = expanded === key;
          const webhookURL = `${pubBase}/api/v1/webhooks/${key}`;
          const missing = ch.missing_fields || [];

          return (
            <div key={key} className="card" style={{ padding: '12px 16px' }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
                <div
                  style={{ display: 'flex', alignItems: 'center', gap: 10, cursor: 'pointer', flex: 1, minWidth: 220 }}
                  onClick={() => setExpanded(isOpen ? null : key)}
                >
                  <div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                      <strong style={{ fontSize: 14.5 }}>{meta.name}</strong>
                      <span className={`badge ${ch.configured ? 'badge-ok' : ''}`}>
                        {ch.configured ? (ch.enabled ? '已启用' : '已配置 · 未启用') : '未配置'}
                      </span>
                      {(key === 'alipay' || key === 'wechat') && (
                        <span style={{ fontSize: 11.5, color: 'var(--muted)' }}>
                          {[ch.support_app && 'App 跳转', ch.support_qr && '二维码'].filter(Boolean).join(' / ') || '未选模式'}
                        </span>
                      )}
                    </div>
                    <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 2 }}>{meta.desc}</div>
                  </div>
                </div>

                <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 12.5, cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={ch.enabled}
                      onChange={(e) => {
                        const next = e.target.checked;
                        updateChannel(key, { enabled: next });
                        if (next && !ch.configured) setExpanded(key);
                      }}
                    />
                    启用
                  </label>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => setExpanded(isOpen ? null : key)}
                  >
                    {isOpen ? <><ChevronUp size={13} /> 收起</> : <><ChevronDown size={13} /> 配置参数</>}
                  </button>
                </div>
              </div>

              {isOpen && (
                <div style={{ marginTop: 14, paddingTop: 14, borderTop: '1px solid var(--border)', display: 'flex', flexDirection: 'column', gap: 10 }}>
                  {missing.length > 0 && (
                    <div style={{ fontSize: 12, color: '#fcd34d' }}>
                      待补充必填项：{missing.join('、')}
                    </div>
                  )}

                  {key === 'alipay' && (
                    <>
                      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>AppID *</label>
                          <input value={ch.app_id} placeholder="202100xxxxxxxx" onChange={(e) => updateChannel(key, { app_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>同步跳转 Return URL（可选）</label>
                          <input value={ch.return_url} placeholder="https://your-site.com/checkout" onChange={(e) => updateChannel(key, { return_url: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>网关环境</label>
                          <select value={ch.sandbox ? '1' : '0'} onChange={(e) => updateChannel(key, { sandbox: e.target.value === '1' })}>
                            <option value="0">正式环境 (openapi.alipay.com)</option>
                            <option value="1">支付宝沙箱 (openapi-sandbox.dl.alipaydev.com)</option>
                          </select>
                        </div>
                      </div>
                      <div style={{ display: 'flex', gap: 18, fontSize: 13 }}>
                        <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                          <input type="checkbox" checked={ch.support_app} onChange={(e) => updateChannel(key, { support_app: e.target.checked })} />
                          支持 App 跳转支付（alipays:// / WAP）
                        </label>
                        <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                          <input type="checkbox" checked={ch.support_qr} onChange={(e) => updateChannel(key, { support_qr: e.target.checked })} />
                          支持当面付二维码（alipay.trade.precreate）
                        </label>
                      </div>
                      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>应用私钥（RSA2 PKCS#8 PEM 或纯 Base64）*</label>
                          <textarea
                            rows={4}
                            className="mono"
                            value={ch.private_key || ''}
                            placeholder={ch.has_private_key ? '已加密保存（留空则保持不变）' : '-----BEGIN PRIVATE KEY-----\n...'}
                            onChange={(e) => updateChannel(key, { private_key: e.target.value, clear_private_key: false })}
                          />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>支付宝公钥（RSA2 PEM 或纯 Base64，用于验签）*</label>
                          <textarea
                            rows={4}
                            className="mono"
                            value={ch.public_key || ''}
                            placeholder="MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A..."
                            onChange={(e) => updateChannel(key, { public_key: e.target.value })}
                          />
                        </div>
                      </div>
                    </>
                  )}

                  {key === 'wechat' && (
                    <>
                      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(210px, 1fr))', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>AppID *</label>
                          <input value={ch.app_id} placeholder="wx1234567890abcdef" onChange={(e) => updateChannel(key, { app_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>商户号 MchID *</label>
                          <input value={ch.merchant_id} placeholder="1600000000" onChange={(e) => updateChannel(key, { merchant_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>商户 API 证书序列号 *</label>
                          <input className="mono" value={ch.mch_serial_no} placeholder="40 位十六进制序列号" onChange={(e) => updateChannel(key, { mch_serial_no: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>APIv3 密钥（必须 32 位）*</label>
                          <input
                            type="password"
                            value={ch.secret || ''}
                            placeholder={ch.has_secret ? '已加密保存（留空则保持不变）' : '32 位 APIv3 密钥'}
                            onChange={(e) => updateChannel(key, { secret: e.target.value, clear_secret: false })}
                          />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>微信支付公钥 ID（可选）</label>
                          <input className="mono" value={ch.public_key_id} placeholder="PUB_KEY_ID_..." onChange={(e) => updateChannel(key, { public_key_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>H5 支付域名 / 网址（App 跳转必填）</label>
                          <input value={ch.h5_domain} placeholder="https://pay.your-domain.com" onChange={(e) => updateChannel(key, { h5_domain: e.target.value })} />
                        </div>
                      </div>
                      <div style={{ display: 'flex', gap: 18, fontSize: 13 }}>
                        <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                          <input type="checkbox" checked={ch.support_app} onChange={(e) => updateChannel(key, { support_app: e.target.checked })} />
                          支持 App 跳转支付（H5 拉起微信 / APP 预下单）
                        </label>
                        <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                          <input type="checkbox" checked={ch.support_qr} onChange={(e) => updateChannel(key, { support_qr: e.target.checked })} />
                          支持 Native 扫码二维码
                        </label>
                      </div>
                      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>商户私钥（apiclient_key.pem）*</label>
                          <textarea
                            rows={4}
                            className="mono"
                            value={ch.private_key || ''}
                            placeholder={ch.has_private_key ? '已加密保存（留空则保持不变）' : '-----BEGIN PRIVATE KEY-----\n...'}
                            onChange={(e) => updateChannel(key, { private_key: e.target.value, clear_private_key: false })}
                          />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>微信支付公钥或平台证书 PEM *</label>
                          <textarea
                            rows={4}
                            className="mono"
                            value={ch.public_key || ''}
                            placeholder="-----BEGIN PUBLIC KEY----- 或 -----BEGIN CERTIFICATE-----"
                            onChange={(e) => updateChannel(key, { public_key: e.target.value })}
                          />
                        </div>
                      </div>
                    </>
                  )}

                  {key === 'stripe' && (
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 10 }}>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>Secret Key (sk_live_... / sk_test_...) *</label>
                        <input
                          type="password"
                          value={ch.api_key || ''}
                          placeholder={ch.has_api_key ? '已加密保存（留空则保持不变）' : 'sk_live_xxxxxxxx'}
                          onChange={(e) => updateChannel(key, { api_key: e.target.value, clear_api_key: false })}
                        />
                      </div>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>Webhook Signing Secret (whsec_...) *</label>
                        <input
                          type="password"
                          value={ch.secret || ''}
                          placeholder={ch.has_secret ? '已加密保存（留空则保持不变）' : 'whsec_xxxxxxxx'}
                          onChange={(e) => updateChannel(key, { secret: e.target.value, clear_secret: false })}
                        />
                      </div>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>Success URL（支付成功跳转）</label>
                        <input value={ch.return_url} placeholder="https://your-site.com/checkout?status=ok" onChange={(e) => updateChannel(key, { return_url: e.target.value })} />
                      </div>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>Cancel URL（取消支付跳转）</label>
                        <input value={ch.cancel_url} placeholder="https://your-site.com/checkout?status=cancel" onChange={(e) => updateChannel(key, { cancel_url: e.target.value })} />
                      </div>
                    </div>
                  )}

                  {key === 'usdt' && (
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 10 }}>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>核账模式</label>
                        <select value={ch.gateway_mode || 'direct'} onChange={(e) => updateChannel(key, { gateway_mode: e.target.value })}>
                          <option value="direct">直连 TRON 链轮询（零抽成，自动唯一小数尾数）</option>
                          <option value="epusdt">Epusdt 自建网关（MD5 签名）</option>
                          <option value="webhook">通用 Webhook 网关（HMAC-SHA256）</option>
                        </select>
                      </div>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>兑 CNY 汇率（默认 7.20）</label>
                        <input type="number" step="0.01" min="1" value={ch.exchange_rate} onChange={(e) => updateChannel(key, { exchange_rate: Number(e.target.value) })} />
                      </div>
                      {(ch.gateway_mode || 'direct') !== 'epusdt' && (
                        <div className="field" style={{ marginBottom: 0, gridColumn: 'span 2' }}>
                          <label>TRC20 收款钱包地址 *</label>
                          <input className="mono" value={ch.wallet_address} placeholder="Txxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" onChange={(e) => updateChannel(key, { wallet_address: e.target.value })} />
                        </div>
                      )}
                      {(ch.gateway_mode || 'direct') === 'direct' && (
                        <div className="field" style={{ marginBottom: 0, gridColumn: 'span 2' }}>
                          <label>TronGrid API Key（可选，建议填写以提高查询限额）</label>
                          <input
                            type="password"
                            value={ch.api_key || ''}
                            placeholder={ch.has_api_key ? '已加密保存（留空则保持不变）' : '在 trongrid.io 申请'}
                            onChange={(e) => updateChannel(key, { api_key: e.target.value, clear_api_key: false })}
                          />
                        </div>
                      )}
                      {ch.gateway_mode === 'epusdt' && (
                        <>
                          <div className="field" style={{ marginBottom: 0 }}>
                            <label>Epusdt 网关地址 *</label>
                            <input value={ch.api_base_url} placeholder="https://epusdt.your-domain.com" onChange={(e) => updateChannel(key, { api_base_url: e.target.value })} />
                          </div>
                          <div className="field" style={{ marginBottom: 0 }}>
                            <label>Epusdt 认证 Token *</label>
                            <input
                              type="password"
                              value={ch.api_key || ''}
                              placeholder={ch.has_api_key ? '已加密保存（留空则保持不变）' : 'epusdt api_auth_token'}
                              onChange={(e) => updateChannel(key, { api_key: e.target.value, clear_api_key: false })}
                            />
                          </div>
                        </>
                      )}
                      {ch.gateway_mode === 'webhook' && (
                        <div className="field" style={{ marginBottom: 0, gridColumn: 'span 2' }}>
                          <label>Webhook 签名密钥（X-USDT-Signature）*</label>
                          <input
                            type="password"
                            value={ch.secret || ''}
                            placeholder={ch.has_secret ? '已加密保存（留空则保持不变）' : '填写 HMAC-SHA256 密钥'}
                            onChange={(e) => updateChannel(key, { secret: e.target.value, clear_secret: false })}
                          />
                        </div>
                      )}
                    </div>
                  )}

                  {key === 'apple_iap' && (
                    <>
                      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(210px, 1fr))', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>Bundle ID *</label>
                          <input value={ch.app_id} placeholder="com.hfdq.swiftbird" onChange={(e) => updateChannel(key, { app_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>Issuer ID *</label>
                          <input className="mono" value={ch.issuer_id} placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" onChange={(e) => updateChannel(key, { issuer_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>Key ID *</label>
                          <input className="mono" value={ch.public_key_id} placeholder="10 位 Key ID" onChange={(e) => updateChannel(key, { public_key_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>环境</label>
                          <select value={ch.sandbox ? '1' : '0'} onChange={(e) => updateChannel(key, { sandbox: e.target.value === '1' })}>
                            <option value="0">Production</option>
                            <option value="1">Sandbox</option>
                          </select>
                        </div>
                      </div>
                      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>In-App Purchase 私钥 (.p8 PEM) *</label>
                          <textarea
                            rows={4}
                            className="mono"
                            value={ch.private_key || ''}
                            placeholder={ch.has_private_key ? '已加密保存（留空则保持不变）' : '-----BEGIN PRIVATE KEY-----\n...'}
                            onChange={(e) => updateChannel(key, { private_key: e.target.value, clear_private_key: false })}
                          />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>Apple Root CA - G3 PEM（可选，严格校验 x5c 链）</label>
                          <textarea
                            rows={4}
                            className="mono"
                            value={ch.public_key || ''}
                            placeholder="-----BEGIN CERTIFICATE-----"
                            onChange={(e) => updateChannel(key, { public_key: e.target.value })}
                          />
                        </div>
                      </div>
                    </>
                  )}

                  {key === 'google_play' && (
                    <>
                      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>应用包名 *</label>
                          <input value={ch.app_id} placeholder="com.hfdq.swiftbird" onChange={(e) => updateChannel(key, { app_id: e.target.value })} />
                        </div>
                        <div className="field" style={{ marginBottom: 0 }}>
                          <label>Pub/Sub 预期 Audience (OIDC aud) *</label>
                          <input
                            type="password"
                            value={ch.secret || ''}
                            placeholder={ch.has_secret ? '已加密保存（留空则保持不变）' : webhookURL}
                            onChange={(e) => updateChannel(key, { secret: e.target.value, clear_secret: false })}
                          />
                        </div>
                      </div>
                      <div className="field" style={{ marginBottom: 0 }}>
                        <label>Service Account JSON 密钥 *</label>
                        <textarea
                          rows={4}
                          className="mono"
                          value={ch.service_account_json || ''}
                          placeholder={ch.has_service_account ? '已加密保存（留空则保持不变）' : '{"type":"service_account","client_email":"...","private_key":"..."}'}
                          onChange={(e) => updateChannel(key, { service_account_json: e.target.value, clear_service_account: false })}
                        />
                      </div>
                    </>
                  )}

                  <div className="mini-stat-row">
                    <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      回调地址：{webhookURL}
                    </span>
                    <button type="button" className="btn btn-sm" onClick={() => void copyWebhook(key)}>
                      <Copy size={11} /> 复制
                    </button>
                  </div>
                </div>
              )}
            </div>
          );
        })}
      </div>
    </form>
  );
}
