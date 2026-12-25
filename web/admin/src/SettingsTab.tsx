import React, { useCallback, useEffect, useState } from 'react';
import { Bot, CheckCircle2, CreditCard, Mail, Save, Send, ShieldAlert, Sparkles } from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AIConfig, PaymentChannelConfig, PaymentConfig, SMTPConfig } from '@swiftbird/shared-types';
import { EMPTY_PAYMENT_CHANNEL, PAYMENT_CHANNEL_KEYS, PaymentSettingsPanel } from './PaymentSettingsPanel';
import type { NotifyFn } from './uiHelpers';

interface Props {
  client: SwiftBirdApiClient;
  notify: NotifyFn;
  onSettingsChanged?: () => void;
}

type Section = 'payment' | 'smtp' | 'ai';

const DEFAULT_PAYMENT: PaymentConfig = {
  sandbox_enabled: true,
  sandbox_locked: false,
  public_base_url: 'https://api.your-domain.com',
  has_saved: false,
  channels: {
    alipay: { ...EMPTY_PAYMENT_CHANNEL },
    wechat: { ...EMPTY_PAYMENT_CHANNEL },
    stripe: { ...EMPTY_PAYMENT_CHANNEL },
    usdt: { ...EMPTY_PAYMENT_CHANNEL },
    apple_iap: { ...EMPTY_PAYMENT_CHANNEL, app_id: 'com.hfdq.swiftbird' },
    google_play: { ...EMPTY_PAYMENT_CHANNEL, app_id: 'com.hfdq.swiftbird' },
  },
};

const DEFAULT_SMTP: SMTPConfig = {
  provider: 'custom',
  host: '',
  port: 465,
  encryption: 'ssl',
  username: '',
  password: '',
  has_password: false,
  from_email: '',
  from_name: '飞羽加速',
  verified: false,
  verified_at: '',
  email_code_enabled: false,
};

const DEFAULT_AI: AIConfig = {
  provider: 'openai_compatible',
  base_url: 'https://api.deepseek.com/v1',
  api_key: '',
  has_api_key: false,
  model: 'deepseek-chat',
  autonomy_mode: 'semi_auto',
  auto_patrol_enabled: true,
  patrol_interval_min: 10,
  control_plane_pub_url: 'https://api.your-domain.com',
  enabled: false,
};

const SMTP_PRESETS: Record<string, Partial<SMTPConfig>> = {
  resend: { provider: 'resend', host: '', port: 465, encryption: 'api', username: 'resend' },
  qq: { provider: 'qq', host: 'smtp.qq.com', port: 465, encryption: 'ssl' },
  aliyun: { provider: 'aliyun', host: 'smtpdm.aliyun.com', port: 465, encryption: 'ssl' },
  custom: { provider: 'custom', encryption: 'ssl', port: 465 },
};

const AI_PRESETS: Record<string, Partial<AIConfig>> = {
  deepseek: { provider: 'openai_compatible', base_url: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  openai: { provider: 'openai_compatible', base_url: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
  siliconflow: { provider: 'openai_compatible', base_url: 'https://api.siliconflow.cn/v1', model: 'Qwen/Qwen2.5-72B-Instruct' },
  gemini: { provider: 'gemini', base_url: 'https://generativelanguage.googleapis.com/v1beta', model: 'gemini-2.5-flash' },
  ollama: { provider: 'openai_compatible', base_url: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:14b' },
};

function sanitizePayment(raw?: PaymentConfig): PaymentConfig {
  const base = raw || DEFAULT_PAYMENT;
  const channels: Record<string, PaymentChannelConfig> = {};
  for (const key of PAYMENT_CHANNEL_KEYS) {
    const src = base.channels?.[key] || EMPTY_PAYMENT_CHANNEL;
    channels[key] = {
      ...EMPTY_PAYMENT_CHANNEL,
      ...src,
      secret: '',
      api_key: '',
      private_key: '',
      service_account_json: '',
      clear_secret: false,
      clear_api_key: false,
      clear_private_key: false,
      clear_service_account: false,
    };
  }
  return {
    sandbox_enabled: Boolean(base.sandbox_enabled && !base.sandbox_locked),
    sandbox_locked: Boolean(base.sandbox_locked),
    public_base_url: base.public_base_url || 'https://api.your-domain.com',
    has_saved: Boolean(base.has_saved),
    channels,
  };
}

export function SettingsTab({ client, notify, onSettingsChanged }: Props) {
  const [section, setSection] = useState<Section>('payment');
  const [payment, setPayment] = useState<PaymentConfig>(DEFAULT_PAYMENT);
  const [smtp, setSmtp] = useState<SMTPConfig>(DEFAULT_SMTP);
  const [ai, setAi] = useState<AIConfig>(DEFAULT_AI);
  const [testEmail, setTestEmail] = useState('');
  const [loading, setLoading] = useState(true);
  const [savingPayment, setSavingPayment] = useState(false);
  const [savingSmtp, setSavingSmtp] = useState(false);
  const [testingSmtp, setTestingSmtp] = useState(false);
  const [savingAi, setSavingAi] = useState(false);
  const [testingAi, setTestingAi] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await client.getAdminSettings();
      setSmtp({ ...res.smtp, password: '' });
      setAi({ ...res.ai, api_key: '' });
      setPayment(sanitizePayment(res.payment));
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : '加载系统设置失败', 'error');
    } finally {
      setLoading(false);
    }
  }, [client, notify]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleSavePayment = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingPayment(true);
    try {
      const res = await client.saveAdminPayment(payment);
      setPayment(sanitizePayment(res.payment));
      notify(`支付配置已保存并热生效（当前启用 ${res.payment_channels.length} 个渠道）`);
      onSettingsChanged?.();
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : '保存支付配置失败', 'error');
    } finally {
      setSavingPayment(false);
    }
  };

  const applySmtpPreset = (key: string) => {
    const p = SMTP_PRESETS[key];
    if (!p) return;
    setSmtp((cur) => ({ ...cur, ...p, verified: false, email_code_enabled: false }));
  };

  const applyAiPreset = (key: string) => {
    const p = AI_PRESETS[key];
    if (!p) return;
    setAi((cur) => ({ ...cur, ...p }));
  };

  const handleSaveSmtp = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingSmtp(true);
    try {
      const res = await client.saveAdminSMTP(smtp);
      setSmtp({ ...res.smtp, password: '' });
      notify('SMTP 配置已保存（密钥已加密存储）');
      onSettingsChanged?.();
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : '保存 SMTP 配置失败', 'error');
    } finally {
      setSavingSmtp(false);
    }
  };

  const handleToggleEmailCode = async (next: boolean) => {
    setSavingSmtp(true);
    try {
      const res = await client.saveAdminSMTP({ ...smtp, email_code_enabled: next });
      setSmtp({ ...res.smtp, password: '' });
      notify(next ? '已开启客户端邮箱验证码登录/注册' : '已关闭邮箱验证码，客户端恢复纯密码模式');
      onSettingsChanged?.();
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : '切换验证码开关失败', 'error');
    } finally {
      setSavingSmtp(false);
    }
  };

  const handleTestSmtp = async () => {
    if (!testEmail.trim()) {
      notify('请先填写测试收件邮箱', 'error');
      return;
    }
    setTestingSmtp(true);
    try {
      const saved = await client.saveAdminSMTP({
        ...smtp,
        email_code_enabled: smtp.verified ? smtp.email_code_enabled : false,
      });
      setSmtp({ ...saved.smtp, password: '' });
      const res = await client.testAdminSMTP(testEmail.trim());
      setSmtp({ ...res.smtp, password: '' });
      notify(`测试邮件已发送至 ${testEmail.trim()}，发信配置已验证通过`);
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : '测试邮件发送失败', 'error');
    } finally {
      setTestingSmtp(false);
    }
  };

  const handleSaveAi = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingAi(true);
    try {
      const res = await client.saveAdminAI(ai);
      setAi({ ...res.ai, api_key: '' });
      notify('AI 运维引擎配置已保存');
      onSettingsChanged?.();
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : '保存 AI 配置失败', 'error');
    } finally {
      setSavingAi(false);
    }
  };

  const handleTestAi = async () => {
    setTestingAi(true);
    try {
      const saved = await client.saveAdminAI(ai);
      setAi({ ...saved.ai, api_key: '' });
      const res = await client.testAdminAI();
      notify(`AI 连通成功：${res.reply.slice(0, 80)}`);
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : 'AI 测试连接失败', 'error');
    } finally {
      setTestingAi(false);
    }
  };

  if (loading) {
    return (
      <div className="card" style={{ padding: 28, color: 'var(--muted)' }}>
        正在加载系统设置...
      </div>
    );
  }

  const isResendApi = smtp.encryption === 'api' || (smtp.provider === 'resend' && !smtp.host);
  const enabledPayCount =
    Object.values(payment.channels).filter((c) => c.enabled && c.configured).length + (payment.sandbox_enabled ? 1 : 0);

  return (
    <div className="list-scroll" style={{ display: 'flex', flexDirection: 'column', gap: 14, paddingBottom: 24 }}>
      {/* Clean segmented section switcher */}
      <div className="dash-seg-bar">
        <div className="dash-seg-tabs">
          <button
            type="button"
            className={`dash-seg-btn ${section === 'payment' ? 'active' : ''}`}
            onClick={() => setSection('payment')}
            style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}
          >
            <CreditCard size={13} /> 支付配置 ({enabledPayCount})
          </button>
          <button
            type="button"
            className={`dash-seg-btn ${section === 'smtp' ? 'active' : ''}`}
            onClick={() => setSection('smtp')}
            style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}
          >
            <Mail size={13} /> 邮箱与验证码
          </button>
          <button
            type="button"
            className={`dash-seg-btn ${section === 'ai' ? 'active' : ''}`}
            onClick={() => setSection('ai')}
            style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}
          >
            <Bot size={13} /> AI 引擎
          </button>
        </div>
        <span style={{ fontSize: 12, color: 'var(--muted)' }}>
          所有密钥均经 AES-256-GCM 加密存储，保存后立即生效
        </span>
      </div>

      {/* Payment Section */}
      {section === 'payment' && (
        <PaymentSettingsPanel
          payment={payment}
          setPayment={setPayment}
          saving={savingPayment}
          onSave={handleSavePayment}
          notify={notify}
        />
      )}

      {/* SMTP Section */}
      {section === 'smtp' && (
        <form className="card" onSubmit={handleSaveSmtp}>
          <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 10 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <Mail size={16} />
              <h3 style={{ margin: 0, fontSize: 15.5 }}>SMTP 发信与邮箱验证码</h3>
              {smtp.verified ? (
                <span className="badge badge-ok" style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                  <CheckCircle2 size={12} /> 已验证连通
                </span>
              ) : (
                <span className="badge badge-warn" style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                  <ShieldAlert size={12} /> 待测试验证
                </span>
              )}
            </div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              <button type="button" className={`btn btn-sm ${smtp.provider === 'resend' ? 'btn-primary' : ''}`} onClick={() => applySmtpPreset('resend')}>Resend</button>
              <button type="button" className={`btn btn-sm ${smtp.provider === 'qq' ? 'btn-primary' : ''}`} onClick={() => applySmtpPreset('qq')}>QQ 邮箱</button>
              <button type="button" className={`btn btn-sm ${smtp.provider === 'aliyun' ? 'btn-primary' : ''}`} onClick={() => applySmtpPreset('aliyun')}>阿里云邮件推送</button>
              <button type="button" className={`btn btn-sm ${smtp.provider === 'custom' ? 'btn-primary' : ''}`} onClick={() => applySmtpPreset('custom')}>自定义 SMTP</button>
            </div>
          </div>

          <p style={{ fontSize: 12.5, color: 'var(--muted)', margin: '6px 0 14px' }}>
            必须先发送测试邮件验证通过，才能开启客户端验证码切换；未开启时客户端保持邮箱 + 密码登录/注册。
          </p>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 12 }}>
            <div className="field">
              <label>发信协议 / 加密方式</label>
              <select
                value={smtp.encryption}
                onChange={(e) => {
                  const enc = e.target.value;
                  setSmtp((c) => ({
                    ...c,
                    encryption: enc,
                    port: enc === 'starttls' ? 587 : enc === 'none' ? 25 : 465,
                    verified: false,
                    email_code_enabled: false,
                  }));
                }}
              >
                <option value="ssl">SMTP + SSL (默认 465)</option>
                <option value="starttls">SMTP + STARTTLS (默认 587)</option>
                <option value="api">Resend HTTP API (推荐)</option>
                <option value="none">纯文本 SMTP (25)</option>
              </select>
            </div>

            {!isResendApi && (
              <>
                <div className="field">
                  <label>SMTP 服务器地址</label>
                  <input
                    value={smtp.host}
                    placeholder="如 smtp.qq.com"
                    onChange={(e) => setSmtp((c) => ({ ...c, host: e.target.value, verified: false, email_code_enabled: false }))}
                  />
                </div>
                <div className="field">
                  <label>端口</label>
                  <input
                    type="number"
                    value={smtp.port}
                    onChange={(e) => setSmtp((c) => ({ ...c, port: Number(e.target.value), verified: false, email_code_enabled: false }))}
                  />
                </div>
                <div className="field">
                  <label>SMTP 用户名</label>
                  <input
                    value={smtp.username}
                    placeholder="发件邮箱账号"
                    onChange={(e) => setSmtp((c) => ({ ...c, username: e.target.value, verified: false, email_code_enabled: false }))}
                  />
                </div>
              </>
            )}

            <div className="field">
              <label>{isResendApi ? 'Resend API Key' : 'SMTP 密码 / 授权码'}</label>
              <input
                type="password"
                value={smtp.password || ''}
                placeholder={smtp.has_password ? '已保存（留空则保持不变）' : (isResendApi ? 're_xxxxxxxx' : '填写授权码或密码')}
                onChange={(e) => setSmtp((c) => ({ ...c, password: e.target.value }))}
              />
            </div>
            <div className="field">
              <label>发件人邮箱</label>
              <input
                type="email"
                value={smtp.from_email}
                placeholder="noreply@yourdomain.com"
                onChange={(e) => setSmtp((c) => ({ ...c, from_email: e.target.value, verified: false, email_code_enabled: false }))}
              />
            </div>
            <div className="field">
              <label>发件人显示名称</label>
              <input
                value={smtp.from_name}
                placeholder="飞羽加速"
                onChange={(e) => setSmtp((c) => ({ ...c, from_name: e.target.value }))}
              />
            </div>
          </div>

          <div
            style={{
              marginTop: 14,
              padding: 12,
              borderRadius: 10,
              background: 'rgba(148,163,184,0.06)',
              border: '1px solid var(--border)',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              flexWrap: 'wrap',
              gap: 12,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <input
                type="email"
                className="search-input"
                value={testEmail}
                onChange={(e) => setTestEmail(e.target.value)}
                placeholder="输入测试收件邮箱"
                style={{ width: 220 }}
              />
              <button type="button" className="btn" disabled={testingSmtp} onClick={handleTestSmtp}>
                <Send size={13} /> {testingSmtp ? '发送中...' : '保存并发送测试邮件'}
              </button>
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: 14, flexWrap: 'wrap' }}>
              <label
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 8,
                  cursor: smtp.verified ? 'pointer' : 'not-allowed',
                  opacity: smtp.verified ? 1 : 0.55,
                  fontSize: 13,
                  fontWeight: 600,
                }}
              >
                <input
                  type="checkbox"
                  checked={Boolean(smtp.email_code_enabled && smtp.verified)}
                  disabled={!smtp.verified || savingSmtp}
                  onChange={(e) => void handleToggleEmailCode(e.target.checked)}
                />
                开启客户端验证码切换
              </label>
              <button type="submit" className="btn btn-primary" disabled={savingSmtp}>
                <Save size={13} /> {savingSmtp ? '保存中...' : '保存 SMTP 配置'}
              </button>
            </div>
          </div>
        </form>
      )}

      {/* AI Engine Section */}
      {section === 'ai' && (
        <form className="card" onSubmit={handleSaveAi}>
          <div className="card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 10 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <Bot size={16} />
              <h3 style={{ margin: 0, fontSize: 15.5 }}>AI 自动化运营引擎</h3>
              <span className={`badge ${ai.enabled && ai.has_api_key ? 'badge-ok' : ''}`}>
                {ai.enabled && ai.has_api_key ? '大模型已启用' : '仅规则巡检模式'}
              </span>
            </div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              <button type="button" className="btn btn-sm" onClick={() => applyAiPreset('deepseek')}>DeepSeek</button>
              <button type="button" className="btn btn-sm" onClick={() => applyAiPreset('siliconflow')}>硅基流动</button>
              <button type="button" className="btn btn-sm" onClick={() => applyAiPreset('openai')}>OpenAI</button>
              <button type="button" className="btn btn-sm" onClick={() => applyAiPreset('gemini')}>Gemini</button>
              <button type="button" className="btn btn-sm" onClick={() => applyAiPreset('ollama')}>本地 Ollama</button>
            </div>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 12, marginTop: 12 }}>
            <div className="field">
              <label>接口协议</label>
              <select value={ai.provider} onChange={(e) => setAi((c) => ({ ...c, provider: e.target.value }))}>
                <option value="openai_compatible">OpenAI 兼容接口</option>
                <option value="gemini">Google Gemini 原生接口</option>
              </select>
            </div>
            <div className="field">
              <label>API Base URL</label>
              <input
                value={ai.base_url}
                placeholder="https://api.deepseek.com/v1"
                onChange={(e) => setAi((c) => ({ ...c, base_url: e.target.value }))}
              />
            </div>
            <div className="field">
              <label>模型名称</label>
              <input
                value={ai.model}
                placeholder="deepseek-chat"
                onChange={(e) => setAi((c) => ({ ...c, model: e.target.value }))}
              />
            </div>
            <div className="field">
              <label>API Key</label>
              <input
                type="password"
                value={ai.api_key || ''}
                placeholder={ai.has_api_key ? '已保存（留空则保持不变）' : 'sk-xxxxxxxx'}
                onChange={(e) => setAi((c) => ({ ...c, api_key: e.target.value }))}
              />
            </div>
            <div className="field">
              <label>自动化执行权限</label>
              <select value={ai.autonomy_mode} onChange={(e) => setAi((c) => ({ ...c, autonomy_mode: e.target.value }))}>
                <option value="semi_auto">半自动（推荐）</option>
                <option value="suggest_only">仅建议</option>
                <option value="full_auto">全自动（提现/删除仍需人工）</option>
              </select>
            </div>
            <div className="field">
              <label>定时巡检间隔（分钟）</label>
              <input
                type="number"
                min={1}
                max={1440}
                value={ai.patrol_interval_min}
                onChange={(e) => setAi((c) => ({ ...c, patrol_interval_min: Number(e.target.value) }))}
              />
            </div>
            <div className="field" style={{ gridColumn: 'span 2' }}>
              <label>控制面公网地址（用于生成一键装机脚本）</label>
              <input
                value={ai.control_plane_pub_url}
                placeholder="https://api.your-domain.com"
                onChange={(e) => setAi((c) => ({ ...c, control_plane_pub_url: e.target.value }))}
              />
            </div>
          </div>

          <div
            style={{
              marginTop: 14,
              padding: 12,
              borderRadius: 10,
              background: 'rgba(148,163,184,0.06)',
              border: '1px solid var(--border)',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              flexWrap: 'wrap',
              gap: 12,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 18, flexWrap: 'wrap', fontSize: 13 }}>
              <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                <input type="checkbox" checked={ai.enabled} onChange={(e) => setAi((c) => ({ ...c, enabled: e.target.checked }))} />
                启用外部大模型
              </label>
              <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                <input type="checkbox" checked={ai.auto_patrol_enabled} onChange={(e) => setAi((c) => ({ ...c, auto_patrol_enabled: e.target.checked }))} />
                开启后台定时巡检
              </label>
            </div>
            <div style={{ display: 'flex', gap: 8 }}>
              <button type="button" className="btn" disabled={testingAi} onClick={handleTestAi}>
                <Sparkles size={13} /> {testingAi ? '测试中...' : '测试 AI 连通'}
              </button>
              <button type="submit" className="btn btn-primary" disabled={savingAi}>
                <Save size={13} /> {savingAi ? '保存中...' : '保存 AI 配置'}
              </button>
            </div>
          </div>
        </form>
      )}
    </div>
  );
}
