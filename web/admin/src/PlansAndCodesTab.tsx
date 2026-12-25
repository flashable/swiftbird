import React, { useState } from 'react';
import { Copy, Pencil, Plus } from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Plan, RedemptionCode } from '@swiftbird/shared-types';
import { TableEmptyRow } from './EmptyState';
import { PaginationBar, usePagination } from './Pagination';
import type { NotifyFn } from './uiHelpers';

function formatCNY(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

function formatGB(bytes: number): string {
  return `${Math.round(bytes / (1024 * 1024 * 1024))} GB`;
}

interface Props {
  client: SwiftBirdApiClient;
  plans: Plan[];
  codes: RedemptionCode[];
  onRefresh: () => Promise<void>;
  notify: NotifyFn;
}

export function PlansAndCodesTab({ client, plans, codes, onRefresh, notify }: Props) {
  const [batchPlanId, setBatchPlanId] = useState<number>(plans[0]?.id || 1);
  const [batchCount, setBatchCount] = useState<number>(5);
  const [codeFilter, setCodeFilter] = useState<'all' | 'unused' | 'used'>('all');

  const [showPlanModal, setShowPlanModal] = useState(false);
  const [editingPlanId, setEditingPlanId] = useState<number | null>(null);
  const [pCode, setPCode] = useState('');
  const [pName, setPName] = useState('');
  const [pDesc, setPDesc] = useState('');
  const [pDays, setPDays] = useState('30');
  const [pDevices, setPDevices] = useState('3');
  const [pGB, setPGB] = useState('120');
  const [pYuan, setPYuan] = useState('28');

  const filteredCodes =
    codeFilter === 'all' ? codes : codes.filter((c) => c.status === codeFilter);
  const planPager = usePagination(plans, 10);
  const codePager = usePagination(filteredCodes, 10);

  function openCreatePlan() {
    setEditingPlanId(null);
    setPCode('');
    setPName('');
    setPDesc('');
    setPDays('30');
    setPDevices('3');
    setPGB('120');
    setPYuan('28');
    setShowPlanModal(true);
  }

  function openEditPlan(p: Plan) {
    setEditingPlanId(p.id);
    setPCode(p.code);
    setPName(p.name);
    setPDesc(p.description || '');
    setPDays(String(p.duration_days));
    setPDevices(String(p.max_devices));
    setPGB(String(Math.round(p.monthly_traffic_bytes / (1024 * 1024 * 1024))));
    setPYuan(String(Number((p.price_cents / 100).toFixed(2))));
    setShowPlanModal(true);
  }

  async function handleSavePlan(e: React.FormEvent) {
    e.preventDefault();
    try {
      const payload = {
        name: pName.trim(),
        description: pDesc.trim(),
        duration_days: Number(pDays),
        max_devices: Number(pDevices),
        monthly_traffic_bytes: Number(pGB) * 1024 * 1024 * 1024,
        price_cents: Math.round(Number(pYuan) * 100),
      };
      if (editingPlanId) {
        await client.updatePlan(editingPlanId, payload);
        notify(`套餐「${payload.name}」已更新（实时同步官网与客户端）`);
      } else {
        await client.createPlan({
          ...payload,
          code: pCode.trim(),
          currency: 'CNY',
          enabled: true,
        });
        notify(`套餐「${payload.name}」已新增`);
      }
      setShowPlanModal(false);
      await onRefresh();
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存套餐失败', 'error');
    }
  }

  return (
    <>
      <div className="card table-card" style={{ flex: '0 1 auto', maxHeight: '34%' }}>
        <div className="card-header">
          <h3 style={{ margin: 0, fontSize: 15 }}>套餐定价管理（实时同步客户端与收银台）</h3>
          <button className="btn btn-primary btn-sm" onClick={openCreatePlan}>
            <Plus size={14} /> 新增套餐
          </button>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>套餐名称 / 编码</th>
                <th>定价</th>
                <th>时长</th>
                <th>并发设备</th>
                <th>月流量</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {planPager.pagedItems.map((p) => (
                <tr key={p.id}>
                  <td>
                    <strong>{p.name}</strong>
                    <div className="mono" style={{ color: 'var(--muted)' }}>{p.code}</div>
                  </td>
                  <td><strong style={{ color: 'var(--accent)' }}>{formatCNY(p.price_cents)}</strong></td>
                  <td>{p.duration_days} 天</td>
                  <td>{p.max_devices} 台</td>
                  <td>{formatGB(p.monthly_traffic_bytes)}</td>
                  <td>
                    <span className={`badge ${p.enabled ? 'badge-ok' : 'badge-warn'}`}>
                      {p.enabled ? '在售' : '已下架'}
                    </span>
                  </td>
                  <td>
                    <div style={{ display: 'flex', gap: 6 }}>
                      <button className="btn btn-sm" onClick={() => openEditPlan(p)}>
                        <Pencil size={12} /> 编辑
                      </button>
                      <button
                        className="btn btn-sm"
                        onClick={async () => {
                          try {
                            await client.updatePlan(p.id, { enabled: !p.enabled });
                            notify(`套餐「${p.name}」已${p.enabled ? '下架' : '上架'}`);
                            await onRefresh();
                          } catch (err) {
                            notify(err instanceof Error ? err.message : '操作失败', 'error');
                          }
                        }}
                      >
                        {p.enabled ? '下架' : '上架'}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationBar
          page={planPager.page}
          totalPages={planPager.totalPages}
          pageSize={planPager.pageSize}
          total={planPager.total}
          startIdx={planPager.startIdx}
          endIdx={planPager.endIdx}
          onPageChange={planPager.setPage}
          onPageSizeChange={planPager.setPageSize}
        />
      </div>

      <div className="card card-fixed">
        <h3 style={{ marginTop: 0, fontSize: 15 }}>批量生成兑换码</h3>
        <div className="inline-form" style={{ marginBottom: 0 }}>
          <div className="field" style={{ marginBottom: 0 }}>
            <label>关联套餐</label>
            <select value={batchPlanId} onChange={(e) => setBatchPlanId(Number(e.target.value))}>
              {plans.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}（{formatCNY(p.price_cents)} / {p.duration_days}天）
                </option>
              ))}
            </select>
          </div>
          <div className="field" style={{ marginBottom: 0 }}>
            <label>数量</label>
            <input
              type="number"
              min={1}
              max={200}
              value={batchCount}
              onChange={(e) => setBatchCount(Number(e.target.value))}
              style={{ width: 90 }}
            />
          </div>
          <button
            className="btn btn-primary"
            onClick={async () => {
              const res = await client.generateRedemptionBatch(batchPlanId, batchCount, 180);
              notify(`已生成批次 ${res.batch_no}（共 ${res.codes.length} 张）`);
              await onRefresh();
            }}
          >
            <Plus size={14} /> 立即生成
          </button>
        </div>
      </div>

      <div className="card table-card">
        <div className="card-header">
          <h3 style={{ margin: 0, fontSize: 15 }}>兑换码列表 ({filteredCodes.length})</h3>
          <div className="chip-bar" style={{ marginBottom: 0 }}>
            {(['all', 'unused', 'used'] as const).map((st) => (
              <button
                key={st}
                className={`chip ${codeFilter === st ? 'active' : ''}`}
                onClick={() => {
                  setCodeFilter(st);
                  codePager.setPage(1);
                }}
              >
                {st === 'all' ? '全部' : st === 'unused' ? '未使用' : '已核销'}
              </button>
            ))}
          </div>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>兑换码</th>
                <th>批次号</th>
                <th>套餐</th>
                <th>状态</th>
                <th>核销用户</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {codePager.pagedItems.length === 0 ? (
                <TableEmptyRow
                  colSpan={6}
                  variant="orders"
                  title="当前筛选下暂无兑换码"
                  description={codeFilter === 'all' ? '可在上方选择套餐与数量一键批量生成兑换码。' : '切换为「全部」查看所有状态的兑换码。'}
                  action={
                    codeFilter !== 'all' ? (
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => {
                          setCodeFilter('all');
                          codePager.setPage(1);
                        }}
                      >
                        查看全部
                      </button>
                    ) : undefined
                  }
                />
              ) : codePager.pagedItems.map((c) => (
                <tr key={c.id}>
                  <td className="mono">{c.code}</td>
                  <td className="mono">{c.batch_no}</td>
                  <td>{plans.find((p) => p.id === c.plan_id)?.name || `#${c.plan_id}`}</td>
                  <td>
                    <span className={`badge ${c.status === 'unused' ? 'badge-ok' : 'badge-warn'}`}>
                      {c.status === 'unused' ? '未使用' : '已核销'}
                    </span>
                  </td>
                  <td>{c.used_by_uid ? `UID #${c.used_by_uid}` : '-'}</td>
                  <td>
                    <button
                      className="btn btn-sm"
                      onClick={() => {
                        void navigator.clipboard.writeText(c.code);
                        notify(`已复制 ${c.code}`);
                      }}
                    >
                      <Copy size={12} /> 复制
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationBar
          page={codePager.page}
          totalPages={codePager.totalPages}
          pageSize={codePager.pageSize}
          total={codePager.total}
          startIdx={codePager.startIdx}
          endIdx={codePager.endIdx}
          onPageChange={codePager.setPage}
          onPageSizeChange={codePager.setPageSize}
        />
      </div>

      {showPlanModal && (
        <div className="modal-backdrop" onClick={() => setShowPlanModal(false)}>
          <form className="modal-card" onClick={(e) => e.stopPropagation()} onSubmit={handleSavePlan}>
            <h3 style={{ marginTop: 0 }}>{editingPlanId ? '编辑套餐定价' : '新增套餐'}</h3>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>套餐编码</label>
                <input
                  value={pCode}
                  onChange={(e) => setPCode(e.target.value)}
                  placeholder="semi_annual"
                  disabled={Boolean(editingPlanId)}
                  required
                />
              </div>
              <div className="field">
                <label>套餐名称</label>
                <input value={pName} onChange={(e) => setPName(e.target.value)} placeholder="半年卡" required />
              </div>
            </div>
            <div className="field">
              <label>简介</label>
              <input value={pDesc} onChange={(e) => setPDesc(e.target.value)} placeholder="180 天有效，支持 5 台设备" />
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>价格 (元)</label>
                <input type="number" step="0.01" value={pYuan} onChange={(e) => setPYuan(e.target.value)} required />
              </div>
              <div className="field">
                <label>有效天数</label>
                <input type="number" value={pDays} onChange={(e) => setPDays(e.target.value)} required />
              </div>
              <div className="field">
                <label>并发设备数</label>
                <input type="number" value={pDevices} onChange={(e) => setPDevices(e.target.value)} required />
              </div>
              <div className="field">
                <label>月流量配额 (GB)</label>
                <input type="number" value={pGB} onChange={(e) => setPGB(e.target.value)} required />
              </div>
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="btn" onClick={() => setShowPlanModal(false)}>取消</button>
              <button type="submit" className="btn btn-primary">{editingPlanId ? '保存修改' : '确认新增'}</button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}
