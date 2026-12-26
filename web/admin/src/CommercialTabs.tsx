import React, { useState } from 'react';
import { Megaphone, MessageSquare, Plus, Trash2, Wallet } from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type {
  AgentProfile,
  Announcement,
  Coupon,
  Ticket,
  WithdrawalRequest,
} from '@swiftbird/shared-types';
import { EmptyState, TableEmptyRow } from './EmptyState';
import { PaginationBar, usePagination } from './Pagination';
import {
  ticketStatusMeta,
  withdrawalStatusMeta,
  type ConfirmOptions,
  type NotifyFn,
} from './uiHelpers';

function formatCNY(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

interface Props {
  tab: 'agents' | 'marketing' | 'tickets';
  client: SwiftBirdApiClient;
  agents: AgentProfile[];
  withdrawals: WithdrawalRequest[];
  coupons: Coupon[];
  announcements: Announcement[];
  tickets: Ticket[];
  onRefresh: () => Promise<void>;
  notify: NotifyFn;
  confirmAction: (opts: ConfirmOptions) => void;
}

export function CommercialTabs({
  tab,
  client,
  agents,
  withdrawals,
  coupons,
  announcements,
  tickets,
  onRefresh,
  notify,
  confirmAction,
}: Props) {
  const [agentUid, setAgentUid] = useState('2');
  const [channelCode, setChannelCode] = useState('');
  const [ratePct, setRatePct] = useState('25');

  const [couponCode, setCouponCode] = useState('');
  const [couponName, setCouponName] = useState('');
  const [couponVal, setCouponVal] = useState('15');
  const [couponAgentUid, setCouponAgentUid] = useState('');

  const [annTitle, setAnnTitle] = useState('');
  const [annContent, setAnnContent] = useState('');

  const [replyText, setReplyText] = useState<Record<number, string>>({});

  const agentPager = usePagination(agents, 10);
  const wdPager = usePagination(withdrawals, 10);
  const couponPager = usePagination(coupons, 10);
  const annPager = usePagination(announcements, 10);
  const ticketPager = usePagination(tickets, 10);

  if (tab === 'agents') {
    return (
      <>
        <div className="card table-card">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
            <h3 style={{ margin: 0, fontSize: 15 }}>
              <Wallet size={15} style={{ verticalAlign: 'middle', marginRight: 6 }} />
              开通 / 调整渠道代理
            </h3>
            <button
              className="btn"
              onClick={async () => {
                const res = await client.settleCommissions(true);
                notify(`已解冻结算 ${res.settled_count} 笔到期/冻结佣金`);
                await onRefresh();
              }}
            >
              手动触发解冻结算
            </button>
          </div>
          <div className="inline-form">
            <div className="field" style={{ marginBottom: 0 }}>
              <label>用户 ID</label>
              <input value={agentUid} onChange={(e) => setAgentUid(e.target.value)} style={{ width: 90 }} />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>渠道码（如 KOL888）</label>
              <input value={channelCode} onChange={(e) => setChannelCode(e.target.value)} placeholder="留空自动生成" />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>分成比例 (%)</label>
              <input value={ratePct} onChange={(e) => setRatePct(e.target.value)} style={{ width: 90 }} />
            </div>
            <button
              className="btn btn-primary"
              onClick={async () => {
                await client.upsertAdminAgent(Number(agentUid), channelCode, Number(ratePct) * 100);
                notify('代理档案已保存');
                await onRefresh();
              }}
            >
              <Plus size={14} /> 保存代理
            </button>
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>代理 ID</th>
                  <th>关联用户</th>
                  <th>渠道码</th>
                  <th>分成比例</th>
                  <th>状态</th>
                </tr>
              </thead>
              <tbody>
                {agentPager.pagedItems.length === 0 ? (
                  <TableEmptyRow
                    colSpan={5}
                    variant="shield"
                    title="暂无渠道代理"
                    description="在上方输入用户 UID 与分成比例即可开通代理，或在「用户与订阅」中一键升级。"
                  />
                ) : agentPager.pagedItems.map((a) => (
                  <tr key={a.id}>
                    <td>#{a.id}</td>
                    <td>UID #{a.user_id}</td>
                    <td className="mono">{a.channel_code}</td>
                    <td>{(a.commission_rate_bps / 100).toFixed(1)}%</td>
                    <td><span className={`badge ${a.status === 'active' ? 'badge-ok' : 'badge-warn'}`}>{a.status === 'active' ? '正常' : a.status}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <PaginationBar
            page={agentPager.page}
            totalPages={agentPager.totalPages}
            pageSize={agentPager.pageSize}
            total={agentPager.total}
            startIdx={agentPager.startIdx}
            endIdx={agentPager.endIdx}
            onPageChange={agentPager.setPage}
            onPageSizeChange={agentPager.setPageSize}
          />
        </div>

        <div className="card table-card">
          <h3 style={{ marginTop: 0, fontSize: 15 }}>提现审批队列</h3>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>单号</th>
                  <th>代理 UID</th>
                  <th>金额</th>
                  <th>收款方式 / 账号</th>
                  <th>状态</th>
                  <th>财务审核</th>
                </tr>
              </thead>
              <tbody>
                {wdPager.pagedItems.length === 0 ? (
                  <TableEmptyRow
                    colSpan={6}
                    variant="orders"
                    title="暂无提现申请"
                    description="渠道代理在代理后台提交可提现余额申请后，财务审核单会显示在这里。"
                  />
                ) : (
                  wdPager.pagedItems.map((w) => (
                    <tr key={w.id}>
                      <td>#{w.id}</td>
                      <td>UID #{w.agent_user_id}</td>
                      <td><strong>{formatCNY(w.amount_cents)}</strong></td>
                      <td className="mono">{w.payout_method} · {w.payout_account}</td>
                      <td>
                        <span className={`badge ${withdrawalStatusMeta(w.status).cls}`}>
                          {withdrawalStatusMeta(w.status).label}
                        </span>
                      </td>
                      <td style={{ display: 'flex', gap: 6 }}>
                        {w.status === 'pending' && (
                          <>
                            <button
                              className="btn btn-primary btn-sm"
                              onClick={() =>
                                confirmAction({
                                  title: `确认提现 #${w.id} 已打款？`,
                                  message: `金额 ${formatCNY(w.amount_cents)}（${w.payout_method} · ${w.payout_account}）。确认后将标记为已打款核销，请确保财务已完成真实转账。`,
                                  confirmLabel: '确认已打款',
                                  onConfirm: async () => {
                                    await client.reviewWithdrawal(w.id, 'paid', '已打款核销');
                                    notify(`提现 #${w.id} 已标记打款完成`);
                                    await onRefresh();
                                  },
                                })
                              }
                            >
                              打款通过
                            </button>
                            <button
                              className="btn btn-danger btn-sm"
                              onClick={() =>
                                confirmAction({
                                  title: `驳回提现 #${w.id}？`,
                                  message: `驳回后，${formatCNY(w.amount_cents)} 将退回代理 UID #${w.agent_user_id} 的可提现余额。`,
                                  confirmLabel: '确认驳回',
                                  danger: true,
                                  onConfirm: async () => {
                                    await client.reviewWithdrawal(w.id, 'rejected', '信息核验未通过');
                                    notify(`提现 #${w.id} 已驳回并退回余额`);
                                    await onRefresh();
                                  },
                                })
                              }
                            >
                              驳回
                            </button>
                          </>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          <PaginationBar
            page={wdPager.page}
            totalPages={wdPager.totalPages}
            pageSize={wdPager.pageSize}
            total={wdPager.total}
            startIdx={wdPager.startIdx}
            endIdx={wdPager.endIdx}
            onPageChange={wdPager.setPage}
            onPageSizeChange={wdPager.setPageSize}
          />
        </div>
      </>
    );
  }

  if (tab === 'marketing') {
    return (
      <>
        <div className="card table-card">
          <h3 style={{ marginTop: 0, fontSize: 15 }}>
            <Megaphone size={15} style={{ verticalAlign: 'middle', marginRight: 6 }} />
            创建优惠券
          </h3>
          <div className="inline-form">
            <div className="field" style={{ marginBottom: 0 }}>
              <label>优惠码</label>
              <input value={couponCode} onChange={(e) => setCouponCode(e.target.value)} placeholder="SAVE15" />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>名称</label>
              <input value={couponName} onChange={(e) => setCouponName(e.target.value)} placeholder="节日85折" />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>折扣百分比 (%)</label>
              <input value={couponVal} onChange={(e) => setCouponVal(e.target.value)} style={{ width: 90 }} />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>绑定 KOL / 代理（选填）</label>
              <select value={couponAgentUid} onChange={(e) => setCouponAgentUid(e.target.value)}>
                <option value="">不绑定（通用促销券）</option>
                {agents.map((a) => (
                  <option key={a.id} value={String(a.user_id)}>
                    {a.channel_code} (UID #{a.user_id})
                  </option>
                ))}
              </select>
            </div>
            <button
              className="btn btn-primary"
              onClick={async () => {
                if (!couponCode || !couponName) return;
                const boundId = couponAgentUid ? Number(couponAgentUid) : undefined;
                await client.createAdminCoupon({
                  code: couponCode,
                  name: couponName,
                  discount_type: 'percent',
                  discount_value: Number(couponVal),
                  ...(boundId && boundId > 0 ? { bound_agent_id: boundId } : {}),
                });
                setCouponCode('');
                setCouponName('');
                setCouponAgentUid('');
                notify(boundId ? 'KOL 专属优惠码已发布（折扣与返佣可共存）' : '优惠券已发布');
                await onRefresh();
              }}
            >
              <Plus size={14} /> 发布优惠券
            </button>
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>优惠码</th>
                  <th>名称</th>
                  <th>折扣</th>
                  <th>绑定渠道</th>
                  <th>已用 / 上限</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {couponPager.pagedItems.length === 0 ? (
                  <TableEmptyRow
                    colSpan={7}
                    variant="orders"
                    title="暂无优惠券"
                    description="可在上方输入优惠码与折扣比例立即发布促销活动。"
                  />
                ) : couponPager.pagedItems.map((c) => {
                  const boundAgent = c.bound_agent_id ? agents.find((a) => a.user_id === c.bound_agent_id) : undefined;
                  return (
                  <tr key={c.id}>
                    <td className="mono">{c.code}</td>
                    <td>{c.name}</td>
                    <td>{c.discount_type === 'percent' ? `${c.discount_value}% 折扣` : formatCNY(c.discount_value)}</td>
                    <td className="mono">{boundAgent ? boundAgent.channel_code : c.bound_agent_id ? `UID #${c.bound_agent_id}` : '-'}</td>
                    <td>{c.used_count} / {c.max_uses}</td>
                    <td>
                      <span className={`badge ${c.enabled ? 'badge-ok' : 'badge-warn'}`}>
                        {c.enabled ? '生效中' : '已停用'}
                      </span>
                    </td>
                    <td>
                      <button
                        className="btn btn-sm"
                        onClick={async () => {
                          try {
                            await client.toggleAdminCoupon(c.id, !c.enabled);
                            notify(`优惠码 ${c.code} 已${c.enabled ? '停用' : '启用'}`);
                            await onRefresh();
                          } catch (err) {
                            notify(err instanceof Error ? err.message : '操作失败', 'error');
                          }
                        }}
                      >
                        {c.enabled ? '停用' : '启用'}
                      </button>
                    </td>
                  </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <PaginationBar
            page={couponPager.page}
            totalPages={couponPager.totalPages}
            pageSize={couponPager.pageSize}
            total={couponPager.total}
            startIdx={couponPager.startIdx}
            endIdx={couponPager.endIdx}
            onPageChange={couponPager.setPage}
            onPageSizeChange={couponPager.setPageSize}
          />
        </div>

        <div className="card table-card">
          <h3 style={{ marginTop: 0, fontSize: 15 }}>系统公告发布</h3>
          <div className="inline-form">
            <div className="field" style={{ marginBottom: 0, flex: 1 }}>
              <label>公告标题</label>
              <input value={annTitle} onChange={(e) => setAnnTitle(e.target.value)} placeholder="线路维护通知 / 节日福利" />
            </div>
            <div className="field" style={{ marginBottom: 0, flex: 2 }}>
              <label>公告正文</label>
              <input value={annContent} onChange={(e) => setAnnContent(e.target.value)} placeholder="填写展示在客户端与官网的通知正文" />
            </div>
            <button
              className="btn btn-primary"
              onClick={async () => {
                if (!annTitle || !annContent) return;
                await client.createAdminAnnouncement(annTitle, annContent, false);
                setAnnTitle('');
                setAnnContent('');
                notify('公告已发布');
                await onRefresh();
              }}
            >
              发布公告
            </button>
          </div>
          <div className="list-scroll">
            {annPager.pagedItems.length === 0 ? (
              <EmptyState
                variant="tickets"
                compact
                title="暂无系统公告"
                description="在上方填写标题与正文发布后，官网顶部与客户端公告栏将同步展示。"
              />
            ) : annPager.pagedItems.map((a) => (
              <div
                key={a.id}
                style={{
                  padding: '10px 0',
                  borderBottom: '1px solid var(--border)',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 12,
                }}
              >
                <div>
                  <strong>{a.title}</strong>
                  <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 4 }}>{a.content}</div>
                </div>
                <button
                  className="btn btn-danger btn-sm"
                  title="删除公告"
                  onClick={() =>
                    confirmAction({
                      title: `删除公告「${a.title}」？`,
                      message: '删除后官网顶部与客户端公告栏将不再展示这条通知。',
                      confirmLabel: '确认删除',
                      danger: true,
                      onConfirm: async () => {
                        await client.deleteAdminAnnouncement(a.id);
                        notify('公告已删除');
                        await onRefresh();
                      },
                    })
                  }
                >
                  <Trash2 size={12} />
                </button>
              </div>
            ))}
          </div>
          <PaginationBar
            page={annPager.page}
            totalPages={annPager.totalPages}
            pageSize={annPager.pageSize}
            total={annPager.total}
            startIdx={annPager.startIdx}
            endIdx={annPager.endIdx}
            onPageChange={annPager.setPage}
            onPageSizeChange={annPager.setPageSize}
          />
        </div>
      </>
    );
  }

  if (tab === 'tickets') {
    return (
      <div className="card table-card">
        <h3 style={{ marginTop: 0, fontSize: 15 }}>
          <MessageSquare size={15} style={{ verticalAlign: 'middle', marginRight: 6 }} />
          客服工单处理中心 ({tickets.length})
        </h3>
        <div className="list-scroll">
        {ticketPager.pagedItems.length === 0 ? (
          <EmptyState
            variant="tickets"
            title="当前暂无客服工单"
            description="所有用户反馈都已清零，新提交的连接或账单咨询会实时同步到这里。"
          />
        ) : (
          ticketPager.pagedItems.map((t) => (
            <div key={t.id} style={{ padding: 14, border: '1px solid var(--border)', borderRadius: 10, marginBottom: 12 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                <strong>#{t.id} {t.subject} (UID #{t.user_id} · {t.category})</strong>
                <span className={`badge ${ticketStatusMeta(t.status).cls}`}>
                  {ticketStatusMeta(t.status).label}
                </span>
              </div>
              {(t.replies || []).map((r) => (
                <div key={r.id} style={{ fontSize: 12.5, padding: '6px 10px', marginBottom: 6, borderRadius: 8, background: r.is_admin ? 'var(--accent-dim)' : 'var(--bg)' }}>
                  <strong>{r.is_admin ? '客服回复：' : '用户：'}</strong>{r.message}
                </div>
              ))}
              {t.status !== 'closed' && (
                <div style={{ display: 'flex', gap: 8, marginTop: 8 }}>
                  <input
                    style={{ flex: 1, background: 'var(--bg)', border: '1px solid var(--border)', borderRadius: 8, padding: '8px 10px' }}
                    value={replyText[t.id] || ''}
                    onChange={(e) => setReplyText({ ...replyText, [t.id]: e.target.value })}
                    placeholder="输入回复内容..."
                  />
                  <button
                    className="btn btn-primary"
                    onClick={async () => {
                      const msg = (replyText[t.id] || '').trim();
                      if (!msg) return;
                      await client.replyAdminTicket(t.id, msg, 'answered');
                      setReplyText({ ...replyText, [t.id]: '' });
                      notify(`工单 #${t.id} 已回复`);
                      await onRefresh();
                    }}
                  >
                    回复
                  </button>
                  <button
                    className="btn"
                    onClick={async () => {
                      await client.replyAdminTicket(t.id, '工单已解决并结单。', 'closed');
                      notify(`工单 #${t.id} 已关闭`);
                      await onRefresh();
                    }}
                  >
                    结单
                  </button>
                </div>
              )}
            </div>
          ))
        )}
        </div>
        <PaginationBar
          page={ticketPager.page}
          totalPages={ticketPager.totalPages}
          pageSize={ticketPager.pageSize}
          total={ticketPager.total}
          startIdx={ticketPager.startIdx}
          endIdx={ticketPager.endIdx}
          onPageChange={ticketPager.setPage}
          onPageSizeChange={ticketPager.setPageSize}
        />
      </div>
    );
  }

  return null;
}
