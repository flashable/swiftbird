import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  Bot,
  CheckCircle2,
  ClipboardList,
  Play,
  Radar,
  RefreshCw,
  Send,
  Settings,
  Terminal,
  XCircle,
} from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type {
  AIChatMessage,
  AIConfig,
  AdminNode,
  AiOpsAction,
  AiOpsAuditLog,
  AiOpsDeployJob,
  PatrolSummary,
} from '@swiftbird/shared-types';
import { EmptyState, TableEmptyRow } from './EmptyState';
import type { NotifyFn } from './uiHelpers';

interface Props {
  client: SwiftBirdApiClient;
  nodes: AdminNode[];
  onRefreshAll: () => Promise<void>;
  onOpenSettings: () => void;
  notify: NotifyFn;
}

type SubTab = 'actions' | 'deploy' | 'chat' | 'audit';

function autonomyLabel(mode?: string): string {
  switch (mode) {
    case 'full_auto':
      return '全自动';
    case 'suggest_only':
      return '仅建议';
    default:
      return '半自动';
  }
}

function severityMeta(sev: string): { label: string; color: string; bg: string } {
  switch (sev) {
    case 'critical':
      return { label: '严重', color: '#fca5a5', bg: 'rgba(239,68,68,0.16)' };
    case 'warning':
      return { label: '警告', color: '#fcd34d', bg: 'rgba(245,158,11,0.16)' };
    default:
      return { label: '提示', color: '#7dd3fc', bg: 'rgba(14,165,233,0.16)' };
  }
}

function statusMeta(st: string): { label: string; color: string } {
  switch (st) {
    case 'pending':
      return { label: '待处理', color: '#fcd34d' };
    case 'executed':
      return { label: '已执行', color: '#6ee7b7' };
    case 'dismissed':
      return { label: '已忽略/恢复', color: 'var(--muted)' };
    case 'failed':
      return { label: '执行失败', color: '#fca5a5' };
    case 'running':
      return { label: '执行中', color: '#38bdf8' };
    case 'success':
      return { label: '成功', color: '#6ee7b7' };
    default:
      return { label: st, color: 'var(--muted)' };
  }
}

function formatTime(iso?: string | null): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', { hour12: false });
}

export function AiOpsTab({ client, nodes, onRefreshAll, onOpenSettings, notify }: Props) {
  const [subTab, setSubTab] = useState<SubTab>('actions');
  const [config, setConfig] = useState<AIConfig | null>(null);
  const [lastPatrol, setLastPatrol] = useState<PatrolSummary | null>(null);
  const [actions, setActions] = useState<AiOpsAction[]>([]);
  const [actionFilter, setActionFilter] = useState<'all' | 'pending' | 'executed' | 'dismissed'>('pending');
  const [deployJobs, setDeployJobs] = useState<AiOpsDeployJob[]>([]);
  const [selectedJobId, setSelectedJobId] = useState<number | null>(null);
  const [auditLogs, setAuditLogs] = useState<AiOpsAuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [patrolling, setPatrolling] = useState(false);
  const [busyActionId, setBusyActionId] = useState<number | null>(null);
  const [draftEdits, setDraftEdits] = useState<Record<number, string>>({});

  // SSH deploy form (credentials are transient, never persisted)
  const [sshNodeId, setSshNodeId] = useState<number>(0);
  const [sshHost, setSshHost] = useState('');
  const [sshPort, setSshPort] = useState(22);
  const [sshUser, setSshUser] = useState('root');
  const [sshAuthType, setSshAuthType] = useState<'password' | 'key'>('password');
  const [sshPassword, setSshPassword] = useState('');
  const [sshPrivateKey, setSshPrivateKey] = useState('');
  const [sshCommand, setSshCommand] = useState('');
  const [deploying, setDeploying] = useState(false);

  // Chat state
  const [messages, setMessages] = useState<AIChatMessage[]>([]);
  const [chatInput, setChatInput] = useState('');
  const [chatting, setChatting] = useState(false);
  const chatEndRef = useRef<HTMLDivElement | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await client.getAdminAIOpsOverview('all');
      setConfig(res.config);
      setLastPatrol(res.last_patrol);
      setActions(res.actions || []);
      setDeployJobs(res.deploy_jobs || []);
      setAuditLogs(res.audit_logs || []);
      if (res.deploy_jobs?.length && selectedJobId === null) {
        setSelectedJobId(res.deploy_jobs[0].id);
      }
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : '加载 AI 运维数据失败', 'error');
    } finally {
      setLoading(false);
    }
  }, [client, notify, selectedJobId]);

  useEffect(() => {
    void load();
  }, [load]);

  // Poll running SSH deploy job
  useEffect(() => {
    const running = deployJobs.find((j) => j.status === 'running');
    if (!running) return;
    const timer = window.setInterval(async () => {
      try {
        const res = await client.getAdminSSHDeployJob(running.id);
        setDeployJobs((prev) => prev.map((j) => (j.id === res.job.id ? res.job : j)));
        if (res.job.status !== 'running') {
          window.clearInterval(timer);
          void onRefreshAll();
        }
      } catch {
        // ignore transient poll errors
      }
    }, 2000);
    return () => window.clearInterval(timer);
  }, [client, deployJobs, onRefreshAll]);

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages]);

  const handlePatrol = async () => {
    setPatrolling(true);
    try {
      const res = await client.runAdminAIOpsPatrol();
      setLastPatrol(res.summary);
      setActions(res.actions || []);
      notify(`巡检完成：发现 ${res.summary.findings} 项，自动处理 ${res.summary.auto_executed} 项，待处理 ${res.summary.pending_count} 项`);
      await Promise.all([load(), onRefreshAll()]);
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : '巡检失败', 'error');
    } finally {
      setPatrolling(false);
    }
  };

  const handleExecute = async (act: AiOpsAction) => {
    setBusyActionId(act.id);
    try {
      const override = draftEdits[act.id];
      const res = await client.executeAdminAIOpsAction(act.id, override);
      notify(res.action.result || '执行成功');
      await Promise.all([load(), onRefreshAll()]);
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : '执行失败', 'error');
    } finally {
      setBusyActionId(null);
    }
  };

  const handleDismiss = async (act: AiOpsAction) => {
    setBusyActionId(act.id);
    try {
      await client.dismissAdminAIOpsAction(act.id);
      notify('已忽略该告警');
      await load();
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : '操作失败', 'error');
    } finally {
      setBusyActionId(null);
    }
  };

  const handleSelectNodeForSSH = (nid: number) => {
    setSshNodeId(nid);
    const n = nodes.find((x) => x.id === nid);
    if (n && n.host) {
      setSshHost(n.host);
    }
  };

  const handleStartSSH = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!sshHost.trim()) {
      notify('请填写目标服务器 IP 或域名', 'error');
      return;
    }
    setDeploying(true);
    try {
      const res = await client.startAdminSSHDeploy({
        node_id: sshNodeId || undefined,
        host: sshHost.trim(),
        port: sshPort || 22,
        username: sshUser.trim() || 'root',
        password: sshAuthType === 'password' ? sshPassword : '',
        private_key: sshAuthType === 'key' ? sshPrivateKey : '',
        command: sshCommand.trim() || undefined,
      });
      setDeployJobs((prev) => [res.job, ...prev]);
      setSelectedJobId(res.job.id);
      setSshPassword('');
      setSshPrivateKey('');
      notify(`SSH 装机任务 #${res.job.id} 已启动（密码未保存）`);
    } catch (err: unknown) {
      notify(err instanceof Error ? err.message : '启动 SSH 装机失败', 'error');
    } finally {
      setDeploying(false);
    }
  };

  const handleSendChat = async (preset?: string) => {
    const text = (preset ?? chatInput).trim();
    if (!text || chatting) return;
    const nextHistory: AIChatMessage[] = [...messages, { role: 'user', content: text }];
    setMessages(nextHistory);
    if (!preset) setChatInput('');
    setChatting(true);
    try {
      const res = await client.chatAdminAIOps(text, messages);
      setMessages([...nextHistory, { role: 'assistant', content: res.reply }]);
    } catch (e: unknown) {
      notify(e instanceof Error ? e.message : 'AI 对话请求失败', 'error');
      setMessages([...nextHistory, { role: 'assistant', content: `请求失败：${e instanceof Error ? e.message : '未知错误'}` }]);
    } finally {
      setChatting(false);
    }
  };

  const pendingCount = actions.filter((a) => a.status === 'pending').length;
  const filteredActions = actions.filter((a) => (actionFilter === 'all' ? true : a.status === actionFilter));
  const selectedJob = deployJobs.find((j) => j.id === selectedJobId) || deployJobs[0] || null;

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14, height: '100%', minHeight: 0 }}>
      {/* Top Status & Control Bar */}
      <div className="card" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 12, padding: '14px 16px' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 14, flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <Bot size={20} style={{ color: 'var(--accent)' }} />
            <div>
              <div style={{ fontWeight: 700, fontSize: 15 }}>
                AI 运维中心 · {autonomyLabel(config?.autonomy_mode)}模式
              </div>
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>
                {config?.enabled && config?.has_api_key ? `大模型：${config.model}` : '当前使用内置规则巡检引擎（可在系统设置接入大模型）'}
                {' · '}
                {config?.auto_patrol_enabled ? `定时巡检：每 ${config.patrol_interval_min} 分钟` : '定时巡检：已关闭'}
                {lastPatrol ? ` · 上次巡检：${formatTime(lastPatrol.scanned_at)}` : ''}
              </div>
            </div>
          </div>
        </div>
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <button className="btn btn-sm" onClick={onOpenSettings}>
            <Settings size={13} /> 引擎与权限设置
          </button>
          <button className="btn btn-sm" onClick={() => void load()} disabled={loading}>
            <RefreshCw size={13} /> 刷新
          </button>
          <button className="btn btn-primary btn-sm" onClick={handlePatrol} disabled={patrolling}>
            <Radar size={13} /> {patrolling ? '巡检中...' : '立即全量巡检'}
          </button>
        </div>
      </div>

      {/* Sub-navigation */}
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
        <button className={`btn btn-sm ${subTab === 'actions' ? 'btn-primary' : ''}`} onClick={() => setSubTab('actions')}>
          <AlertTriangle size={13} /> 告警与建议 ({pendingCount} 待处理)
        </button>
        <button className={`btn btn-sm ${subTab === 'deploy' ? 'btn-primary' : ''}`} onClick={() => setSubTab('deploy')}>
          <Terminal size={13} /> 远程 SSH 一键装机 ({deployJobs.length})
        </button>
        <button className={`btn btn-sm ${subTab === 'chat' ? 'btn-primary' : ''}`} onClick={() => setSubTab('chat')}>
          <Bot size={13} /> AI 运维对话
        </button>
        <button className={`btn btn-sm ${subTab === 'audit' ? 'btn-primary' : ''}`} onClick={() => setSubTab('audit')}>
          <ClipboardList size={13} /> 审计日志 ({auditLogs.length})
        </button>
      </div>

      {/* Sub-tab 1: Actions Queue */}
      {subTab === 'actions' && (
        <div className="card" style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {(['pending', 'executed', 'dismissed', 'all'] as const).map((f) => (
              <button
                key={f}
                className={`btn btn-sm ${actionFilter === f ? 'btn-primary' : ''}`}
                onClick={() => setActionFilter(f)}
              >
                {f === 'pending' && `待处理 (${pendingCount})`}
                {f === 'executed' && '已执行'}
                {f === 'dismissed' && '已忽略/恢复'}
                {f === 'all' && `全部 (${actions.length})`}
              </button>
            ))}
          </div>

          <div style={{ flex: 1, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 10 }}>
            {filteredActions.length === 0 ? (
              <EmptyState
                variant="shield"
                title="当前筛选下暂无告警"
                description="集群各项指标处于正常区间，也可点击「立即全量巡检」手动触发一次扫描。"
                action={
                  <button type="button" className="btn btn-sm btn-primary" disabled={patrolling} onClick={() => void handlePatrol()}>
                    立即全量巡检
                  </button>
                }
              />
            ) : (
              filteredActions.map((act) => {
                const sev = severityMeta(act.severity);
                const st = statusMeta(act.status);
                let parsedDraft = '';
                if (act.action_type === 'draft_ticket_reply') {
                  try {
                    parsedDraft = JSON.parse(act.payload_json || '{}').message || '';
                  } catch {
                    parsedDraft = '';
                  }
                }
                const draftValue = draftEdits[act.id] ?? parsedDraft;
                return (
                  <div
                    key={act.id}
                    style={{
                      padding: 14,
                      borderRadius: 10,
                      border: '1px solid var(--border)',
                      background: 'rgba(148,163,184,0.04)',
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 8,
                    }}
                  >
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 10, flexWrap: 'wrap' }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                        <span style={{ fontSize: 11, fontWeight: 700, padding: '2px 8px', borderRadius: 999, color: sev.color, background: sev.bg }}>
                          {sev.label}
                        </span>
                        <span style={{ fontSize: 11, padding: '2px 8px', borderRadius: 999, border: '1px solid var(--border)', color: act.risk_level === 'high' ? '#fca5a5' : '#6ee7b7' }}>
                          {act.risk_level === 'high' ? '高风险 · 需审批' : '低风险 · 可自愈'}
                        </span>
                        <strong style={{ fontSize: 14 }}>{act.title}</strong>
                      </div>
                      <span style={{ fontSize: 12, color: st.color, fontWeight: 600 }}>
                        {st.label}{act.auto_executed ? '（AI 自动）' : ''}
                      </span>
                    </div>

                    {act.detail && <div style={{ fontSize: 12.5, color: 'var(--muted)' }}>{act.detail}</div>}
                    {act.suggestion && <div style={{ fontSize: 12.5 }}>{act.suggestion}</div>}

                    {act.status === 'pending' && act.action_type === 'draft_ticket_reply' && (
                      <div className="field" style={{ marginBottom: 4 }}>
                        <label>可编辑回复内容（点击「批准并回复」将发送给用户）</label>
                        <textarea
                          rows={2}
                          value={draftValue}
                          onChange={(e) => setDraftEdits((prev) => ({ ...prev, [act.id]: e.target.value }))}
                        />
                      </div>
                    )}

                    {act.result && (
                      <div style={{ fontSize: 12, color: '#6ee7b7' }}>
                        结果：{act.result}（{formatTime(act.resolved_at)}）
                      </div>
                    )}

                    {act.status === 'pending' && (
                      <div style={{ display: 'flex', gap: 8, marginTop: 2 }}>
                        <button
                          className="btn btn-primary btn-sm"
                          disabled={busyActionId === act.id}
                          onClick={() => void handleExecute(act)}
                        >
                          <Play size={12} />{' '}
                          {act.action_type === 'draft_ticket_reply'
                            ? '批准并回复工单'
                            : act.action_type === 'remind_only'
                              ? '确认知晓'
                              : '批准并执行'}
                        </button>
                        <button
                          className="btn btn-sm"
                          disabled={busyActionId === act.id}
                          onClick={() => void handleDismiss(act)}
                        >
                          <XCircle size={12} /> 忽略
                        </button>
                      </div>
                    )}
                  </div>
                );
              })
            )}
          </div>
        </div>
      )}

      {/* Sub-tab 2: SSH Remote Deploy */}
      {subTab === 'deploy' && (
        <div style={{ display: 'grid', gridTemplateColumns: 'minmax(320px, 420px) 1fr', gap: 14, flex: 1, minHeight: 0 }}>
          <form className="card" onSubmit={handleStartSSH} style={{ overflowY: 'auto' }}>
            <h3 style={{ marginTop: 0, fontSize: 15 }}>发起 SSH 远程装机</h3>
            <p style={{ fontSize: 12, color: 'var(--muted)', marginTop: 4 }}>
              SSH 密码与私钥<strong>仅在内存中用于本次连接</strong>，绝不落库或写入日志。装机成功后将自动把关联节点标记为在线。
            </p>
            <div className="field">
              <label>关联节点（可选）</label>
              <select value={sshNodeId} onChange={(e) => handleSelectNodeForSSH(Number(e.target.value))}>
                <option value={0}>不关联（直接填写主机 IP）</option>
                {nodes.map((n) => (
                  <option key={n.id} value={n.id}>
                    #{n.id} {n.name} ({n.host})
                  </option>
                ))}
              </select>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 90px', gap: 10 }}>
              <div className="field">
                <label>服务器 IP / 域名</label>
                <input value={sshHost} onChange={(e) => setSshHost(e.target.value)} placeholder="如 43.131.56.208" />
              </div>
              <div className="field">
                <label>SSH 端口</label>
                <input type="number" value={sshPort} onChange={(e) => setSshPort(Number(e.target.value))} />
              </div>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>用户名</label>
                <input value={sshUser} onChange={(e) => setSshUser(e.target.value)} placeholder="root" />
              </div>
              <div className="field">
                <label>认证方式</label>
                <select value={sshAuthType} onChange={(e) => setSshAuthType(e.target.value as 'password' | 'key')}>
                  <option value="password">密码</option>
                  <option value="key">SSH 私钥</option>
                </select>
              </div>
            </div>
            {sshAuthType === 'password' ? (
              <div className="field">
                <label>SSH 密码（不落库）</label>
                <input type="password" value={sshPassword} onChange={(e) => setSshPassword(e.target.value)} placeholder="输入临时 SSH 密码" />
              </div>
            ) : (
              <div className="field">
                <label>SSH 私钥 PEM（不落库）</label>
                <textarea rows={3} value={sshPrivateKey} onChange={(e) => setSshPrivateKey(e.target.value)} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" />
              </div>
            )}
            <div className="field">
              <label>执行命令（留空则自动运行 deploy/node-install.sh）</label>
              <textarea
                rows={3}
                value={sshCommand}
                onChange={(e) => setSshCommand(e.target.value)}
                placeholder="留空默认执行节点一键安装脚本，也可填入自定义排障命令如：uname -a && free -m"
              />
            </div>
            <button type="submit" className="btn btn-primary" style={{ width: '100%' }} disabled={deploying}>
              <Terminal size={14} /> {deploying ? '正在连接并启动...' : '开始远程执行'}
            </button>
          </form>

          <div className="card" style={{ display: 'flex', flexDirection: 'column', minHeight: 0, gap: 10 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <h3 style={{ margin: 0, fontSize: 15 }}>装机任务日志</h3>
              <select
                className="search-input"
                style={{ width: 280 }}
                value={selectedJob?.id ?? ''}
                onChange={(e) => setSelectedJobId(Number(e.target.value))}
              >
                {deployJobs.length === 0 && <option value="">暂无任务记录</option>}
                {deployJobs.map((j) => (
                  <option key={j.id} value={j.id}>
                    #{j.id} {j.username}@{j.host}:{j.port} [{statusMeta(j.status).label}]
                  </option>
                ))}
              </select>
            </div>
            {selectedJob && (
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>
                命令：<code>{selectedJob.command}</code> · 开始：{formatTime(selectedJob.started_at)}
                {selectedJob.error_msg ? <span style={{ color: '#fca5a5' }}> · 错误：{selectedJob.error_msg}</span> : null}
              </div>
            )}
            <pre
              style={{
                flex: 1,
                minHeight: 220,
                margin: 0,
                padding: 12,
                borderRadius: 8,
                background: '#05080f',
                color: '#cbd5e1',
                fontSize: 12,
                lineHeight: 1.55,
                overflow: 'auto',
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-all',
              }}
            >
              {selectedJob ? selectedJob.log_output || '(无输出)' : '在左侧发起任务后，此处将实时显示 SSH 执行输出。'}
            </pre>
          </div>
        </div>
      )}

      {/* Sub-tab 3: AI Chat */}
      {subTab === 'chat' && (
        <div className="card" style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', gap: 10 }}>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {[
              '总结当前集群健康状况和最紧急的 3 件事',
              '帮我起草一则全站维护/线路优化公告',
              '有哪些节点需要优先扩容或更换？',
            ].map((q) => (
              <button key={q} className="btn btn-sm" disabled={chatting} onClick={() => void handleSendChat(q)}>
                {q}
              </button>
            ))}
          </div>
          <div style={{ flex: 1, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 10, padding: 8, borderRadius: 8, border: '1px solid var(--border)', background: 'var(--bg)' }}>
            {messages.length === 0 ? (
              <EmptyState
                variant="radar"
                title="AI 运维助手已就绪"
                description="每次提问都会自动注入节点、用户、工单与待处理告警的实时快照，直接输入或点击上方快捷指令开始。"
              />
            ) : (
              messages.map((m, idx) => (
                <div
                  key={idx}
                  style={{
                    alignSelf: m.role === 'user' ? 'flex-end' : 'flex-start',
                    maxWidth: '82%',
                    padding: '10px 14px',
                    borderRadius: 12,
                    fontSize: 13,
                    lineHeight: 1.65,
                    whiteSpace: 'pre-wrap',
                    background: m.role === 'user' ? 'rgba(0,191,232,0.18)' : 'var(--surface-2)',
                    border: '1px solid var(--border)',
                  }}
                >
                  {m.content}
                </div>
              ))
            )}
            <div ref={chatEndRef} />
          </div>
          <form
            style={{ display: 'flex', gap: 8 }}
            onSubmit={(e) => {
              e.preventDefault();
              void handleSendChat();
            }}
          >
            <input
              className="search-input"
              value={chatInput}
              disabled={chatting}
              onChange={(e) => setChatInput(e.target.value)}
              placeholder="向 AI 运维助手提问（如：排查节点失联、分析用户增长、起草工单回复）..."
            />
            <button type="submit" className="btn btn-primary" disabled={chatting || !chatInput.trim()}>
              <Send size={13} /> {chatting ? '思考中...' : '发送'}
            </button>
          </form>
        </div>
      )}

      {/* Sub-tab 4: Audit Logs */}
      {subTab === 'audit' && (
        <div className="card card-fixed" style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
          <div className="table-scroll" style={{ flex: 1 }}>
            <table>
              <thead>
                <tr>
                  <th>时间</th>
                  <th>执行者</th>
                  <th>动作</th>
                  <th>目标</th>
                  <th>摘要</th>
                  <th>状态</th>
                </tr>
              </thead>
              <tbody>
                {auditLogs.length === 0 ? (
                  <TableEmptyRow
                    colSpan={6}
                    variant="shield"
                    title="暂无 AI 运维审计日志"
                    description="AI 自动巡检修复或管理员批准执行的每项动作都会自动留痕记录。"
                  />
                ) : (
                  auditLogs.map((l) => (
                    <tr key={l.id}>
                      <td style={{ whiteSpace: 'nowrap', fontSize: 12 }}>{formatTime(l.created_at)}</td>
                      <td>{l.actor === 'ai_auto' ? 'AI 自动' : '管理员'}</td>
                      <td><code>{l.action}</code></td>
                      <td><code>{l.target}</code></td>
                      <td>{l.summary}</td>
                      <td style={{ color: l.success ? '#6ee7b7' : '#fca5a5' }}>{l.success ? '成功' : '失败'}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
