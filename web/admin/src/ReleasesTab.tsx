import React, { useState } from 'react';
import {
  Copy,
  Download,
  Globe,
  Pencil,
  Plus,
  Trash2,
  Upload,
} from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AppRelease } from '@swiftbird/shared-types';
import { TableEmptyRow } from './EmptyState';
import { PaginationBar, usePagination } from './Pagination';
import type { ConfirmOptions, NotifyFn } from './uiHelpers';

const PLATFORMS: {
  key: string;
  label: string;
  defaultArch: string;
  defaultOS: string;
  defaultExt: string;
}[] = [
  { key: 'windows', label: 'Windows', defaultArch: 'x64', defaultOS: 'Windows 10 / 11 (64位)', defaultExt: '.exe' },
  { key: 'macos', label: 'macOS', defaultArch: 'universal', defaultOS: 'macOS 12+ (Apple Silicon / Intel)', defaultExt: '.dmg' },
  { key: 'android', label: 'Android', defaultArch: 'arm64-v8a', defaultOS: 'Android 7.0+ (16KB 对齐)', defaultExt: '.apk' },
  { key: 'ios', label: 'iOS', defaultArch: 'App Store', defaultOS: 'iOS 15.0+ / iPadOS', defaultExt: '' },
  { key: 'harmony', label: '鸿蒙 NEXT', defaultArch: 'HarmonyOS NEXT', defaultOS: 'HarmonyOS NEXT 5.0+', defaultExt: '.hap' },
];

function formatMB(bytes?: number): string {
  if (!bytes || bytes <= 0) return '商店分发';
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function platformLabel(key: string): string {
  return PLATFORMS.find((p) => p.key === key)?.label || key;
}

interface Props {
  client: SwiftBirdApiClient;
  releases: AppRelease[];
  onRefresh: () => Promise<void>;
  notify: NotifyFn;
  confirmAction: (opts: ConfirmOptions) => void;
}

export function ReleasesTab({ client, releases, onRefresh, notify, confirmAction }: Props) {
  const [filterPlatform, setFilterPlatform] = useState<string>('all');
  const [onlyLive, setOnlyLive] = useState(false);
  const [showModal, setShowModal] = useState(false);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [uploading, setUploading] = useState(false);

  const [platform, setPlatform] = useState('android');
  const [version, setVersion] = useState('1.1.0');
  const [versionCode, setVersionCode] = useState('110');
  const [arch, setArch] = useState('arm64-v8a');
  const [minOS, setMinOS] = useState('Android 7.0+ (16KB 对齐)');
  const [fileName, setFileName] = useState('');
  const [fileSizeBytes, setFileSizeBytes] = useState(0);
  const [downloadUrl, setDownloadUrl] = useState('');
  const [sha256, setSha256] = useState('');
  const [changelog, setChangelog] = useState('');
  const [forceUpdate, setForceUpdate] = useState(false);
  const [published, setPublished] = useState(true);

  // Latest active (published) release per platform — exact single package shown on the official website
  const activeByPlatform = PLATFORMS.map((p) => {
    const latest = releases
      .filter((r) => r.platform === p.key && r.published)
      .sort((a, b) => b.version_code - a.version_code || b.id - a.id)[0];
    return { ...p, latest };
  });
  const liveReleaseIds = new Set(
    activeByPlatform.map((p) => p.latest?.id).filter((id): id is number => Boolean(id)),
  );

  const filtered = releases.filter((r) => {
    if (filterPlatform !== 'all' && r.platform !== filterPlatform) return false;
    if (onlyLive && !liveReleaseIds.has(r.id)) return false;
    return true;
  });
  const pager = usePagination(filtered, 10);

  function applyPlatformDefaults(pKey: string) {
    const meta = PLATFORMS.find((p) => p.key === pKey);
    setPlatform(pKey);
    if (meta && !editingId) {
      setArch(meta.defaultArch);
      setMinOS(meta.defaultOS);
    }
  }

  function openCreateModal(presetPlatform = 'windows') {
    const meta = PLATFORMS.find((p) => p.key === presetPlatform) || PLATFORMS[0];
    const currentMaxCode = releases
      .filter((r) => r.platform === meta.key)
      .reduce((m, r) => Math.max(m, r.version_code), 100);
    setEditingId(null);
    setPlatform(meta.key);
    setVersion('1.1.0');
    setVersionCode(String(currentMaxCode + 10));
    setArch(meta.defaultArch);
    setMinOS(meta.defaultOS);
    setFileName('');
    setFileSizeBytes(0);
    setDownloadUrl('');
    setSha256('');
    setChangelog('优化线路切换速度与连接稳定性');
    setForceUpdate(false);
    setPublished(true);
    setShowModal(true);
  }

  function openEditModal(r: AppRelease) {
    setEditingId(r.id);
    setPlatform(r.platform);
    setVersion(r.version);
    setVersionCode(String(r.version_code));
    setArch(r.arch || '');
    setMinOS(r.min_os_version || '');
    setFileName(r.file_name || '');
    setFileSizeBytes(r.file_size_bytes || 0);
    setDownloadUrl(r.download_url);
    setSha256(r.sha256 || '');
    setChangelog(r.changelog || '');
    setForceUpdate(r.force_update);
    setPublished(r.published);
    setShowModal(true);
  }

  async function handleFileUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    try {
      const res = await client.uploadReleasePackage(file);
      setFileName(res.file_name);
      setFileSizeBytes(res.file_size_bytes);
      setSha256(res.sha256);
      setDownloadUrl(res.download_url);
      notify(`安装包 ${res.file_name} 上传完成，已自动计算 SHA256`);
    } catch (err) {
      notify(err instanceof Error ? err.message : '上传安装包失败');
    } finally {
      setUploading(false);
      e.target.value = '';
    }
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    const payload: Partial<AppRelease> = {
      platform,
      version: version.trim(),
      version_code: Number(versionCode) || 100,
      arch: arch.trim(),
      min_os_version: minOS.trim(),
      file_name: fileName.trim(),
      file_size_bytes: fileSizeBytes,
      download_url: downloadUrl.trim(),
      sha256: sha256.trim(),
      changelog: changelog.trim(),
      force_update: forceUpdate,
      published,
    };
    if (editingId) {
      await client.updateAdminRelease(editingId, payload);
      notify(`已更新 ${platformLabel(platform)} v${payload.version}`);
    } else {
      await client.createAdminRelease(payload);
      notify(`已发布 ${platformLabel(platform)} v${payload.version}（已同步至官网下载页）`);
    }
    setShowModal(false);
    await onRefresh();
  }

  return (
    <>
      <div className="card card-fixed">
        <div className="card-header" style={{ marginBottom: 10 }}>
          <div>
            <div style={{ fontWeight: 600, fontSize: 15 }}>
              五端安装包托管与官网同步状态
            </div>
            <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 3 }}>
              官网每个平台<strong>仅展示唯一最新的已上架安装包</strong>；发布新版本或点「设为官网最新」时，旧版本会自动归档为历史记录。
            </div>
          </div>
          <div style={{ display: 'flex', gap: 8 }}>
            <a
              href="http://127.0.0.1:3000/#download"
              target="_blank"
              rel="noreferrer"
              className="btn"
              style={{ textDecoration: 'none' }}
            >
              <Globe size={14} /> 预览官网下载页
            </a>
            <button className="btn btn-primary" onClick={() => openCreateModal('windows')}>
              <Plus size={14} /> 发布新版本 / 上传包
            </button>
          </div>
        </div>

        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(5, minmax(0, 1fr))',
            gap: 10,
            marginBottom: 12,
          }}
        >
          {activeByPlatform.map((p) => (
            <div
              key={p.key}
              style={{
                background: 'var(--bg)',
                border: '1px solid var(--border)',
                borderRadius: 10,
                padding: '10px 12px',
              }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <strong style={{ fontSize: 13 }}>{p.label}</strong>
                <span className={`badge ${p.latest ? 'badge-ok' : 'badge-warn'}`}>
                  {p.latest ? `v${p.latest.version}` : '未上架'}
                </span>
              </div>
              <div className="mono" style={{ color: 'var(--muted)', fontSize: 11, marginTop: 5 }}>
                {p.latest ? `${formatMB(p.latest.file_size_bytes)} · 下载 ${p.latest.download_count || 0} 次` : '请发布版本'}
              </div>
            </div>
          ))}
        </div>

        <div className="chip-bar" style={{ marginBottom: 0 }}>
          <button
            className={`chip ${filterPlatform === 'all' ? 'active' : ''}`}
            onClick={() => {
              setFilterPlatform('all');
              pager.setPage(1);
            }}
          >
            全部平台 ({releases.length})
          </button>
          {PLATFORMS.map((p) => (
            <button
              key={p.key}
              className={`chip ${filterPlatform === p.key ? 'active' : ''}`}
              onClick={() => {
                setFilterPlatform(p.key);
                pager.setPage(1);
              }}
            >
              {p.label} ({releases.filter((r) => r.platform === p.key).length})
            </button>
          ))}
          <button
            className={`chip ${onlyLive ? 'active' : ''}`}
            onClick={() => {
              setOnlyLive((v) => !v);
              pager.setPage(1);
            }}
          >
            仅看官网展示中 ({liveReleaseIds.size})
          </button>
        </div>
      </div>

      <div className="card table-card">
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>平台 / 架构</th>
                <th>版本 / 状态</th>
                <th>安装包与校验</th>
                <th>更新日志</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {pager.pagedItems.length === 0 ? (
                <TableEmptyRow
                  colSpan={5}
                  variant="servers"
                  title="当前平台暂无版本记录"
                  description="点击右上角「发布新版本 / 上传包」即可上传安装包并同步官网下载页。"
                  action={
                    <button type="button" className="btn btn-sm btn-primary" onClick={() => openCreateModal(filterPlatform === 'all' ? 'windows' : filterPlatform)}>
                      发布新版本
                    </button>
                  }
                />
              ) : pager.pagedItems.map((r) => {
                const isLive = liveReleaseIds.has(r.id);
                return (
                <tr key={r.id}>
                  <td>
                    <strong>{platformLabel(r.platform)}</strong>
                    <div className="mono" style={{ color: 'var(--muted)', marginTop: 2 }}>
                      {r.arch || '-'} · {r.min_os_version || '-'}
                    </div>
                  </td>
                  <td>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      <strong className="mono">v{r.version}</strong>
                      <span className="mono" style={{ color: 'var(--muted)' }}>({r.version_code})</span>
                    </div>
                    <div style={{ display: 'flex', gap: 5, marginTop: 4 }}>
                      <span className={`badge ${isLive ? 'badge-ok' : 'badge-warn'}`}>
                        {isLive ? '官网展示中（最新）' : '历史归档（官网隐藏）'}
                      </span>
                      {r.force_update && <span className="badge badge-danger">强制更新</span>}
                    </div>
                  </td>
                  <td style={{ maxWidth: 300 }}>
                    <div style={{ fontSize: 12.5 }}>
                      {r.file_name || '外部直链'} · <span style={{ color: 'var(--accent)' }}>{formatMB(r.file_size_bytes)}</span>
                    </div>
                    <div className="mono" style={{ color: 'var(--muted)', fontSize: 11, marginTop: 2, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      {r.sha256 ? `SHA256: ${r.sha256.slice(0, 18)}…` : '商店签名分发'} · 下载 {r.download_count || 0} 次
                    </div>
                  </td>
                  <td style={{ maxWidth: 260, fontSize: 12.5, color: 'var(--muted)' }}>{r.changelog || '-'}</td>
                  <td>
                    <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap' }}>
                      <a
                        href={r.download_url}
                        target="_blank"
                        rel="noreferrer"
                        className="btn btn-sm"
                        style={{ textDecoration: 'none' }}
                        title="测试下载链接"
                      >
                        <Download size={12} /> 下载
                      </a>
                      <button
                        className="btn btn-sm"
                        title="复制下载链接"
                        onClick={() => {
                          void navigator.clipboard.writeText(r.download_url);
                          notify('已复制安装包下载链接');
                        }}
                      >
                        <Copy size={12} />
                      </button>
                      <button
                        className="btn btn-sm"
                        title="编辑版本"
                        onClick={() => openEditModal(r)}
                      >
                        <Pencil size={12} /> 编辑
                      </button>
                      <button
                        className={`btn btn-sm ${!isLive ? 'btn-primary' : ''}`}
                        onClick={async () => {
                          await client.updateAdminRelease(r.id, { published: !isLive });
                          notify(
                            isLive
                              ? `${platformLabel(r.platform)} v${r.version} 已下架（官网已隐藏）`
                              : `${platformLabel(r.platform)} v${r.version} 已设为官网唯一最新安装包`,
                          );
                          await onRefresh();
                        }}
                      >
                        {isLive ? '下架' : '设为官网最新'}
                      </button>
                      <button
                        className="btn btn-danger btn-sm"
                        title="删除版本记录"
                        onClick={() =>
                          confirmAction({
                            title: `删除 ${platformLabel(r.platform)} v${r.version}？`,
                            message: isLive
                              ? '注意：该版本当前正在官网展示！删除后，官网将隐藏该平台下载卡片，直到你把其他版本设为官网最新。'
                              : '删除后该历史版本记录将无法一键回滚（服务器磁盘上的安装包文件需手动清理）。',
                            confirmLabel: '确认删除',
                            danger: true,
                            onConfirm: async () => {
                              try {
                                await client.deleteAdminRelease(r.id);
                                notify(`已删除 ${platformLabel(r.platform)} v${r.version}`);
                                await onRefresh();
                              } catch (err) {
                                notify(err instanceof Error ? err.message : '删除失败', 'error');
                              }
                            },
                          })
                        }
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </td>
                </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        <PaginationBar
          page={pager.page}
          totalPages={pager.totalPages}
          pageSize={pager.pageSize}
          total={pager.total}
          startIdx={pager.startIdx}
          endIdx={pager.endIdx}
          onPageChange={pager.setPage}
          onPageSizeChange={pager.setPageSize}
        />
      </div>

      {showModal && (
        <div className="modal-backdrop" onClick={() => setShowModal(false)}>
          <form className="modal-card" style={{ maxWidth: 620 }} onClick={(e) => e.stopPropagation()} onSubmit={handleSave}>
            <h3 style={{ marginTop: 0 }}>{editingId ? '编辑安装包版本' : '发布新版本 / 上传安装包'}</h3>

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>目标平台</label>
                <select value={platform} onChange={(e) => applyPlatformDefaults(e.target.value)}>
                  {PLATFORMS.map((p) => (
                    <option key={p.key} value={p.key}>{p.label}</option>
                  ))}
                </select>
              </div>
              <div className="field">
                <label>版本号 (SemVer)</label>
                <input value={version} onChange={(e) => setVersion(e.target.value)} placeholder="1.1.0" required />
              </div>
              <div className="field">
                <label>构建号 (VersionCode)</label>
                <input type="number" value={versionCode} onChange={(e) => setVersionCode(e.target.value)} required />
              </div>
            </div>

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>架构 / 分发渠道</label>
                <input value={arch} onChange={(e) => setArch(e.target.value)} placeholder="x64 / universal / arm64-v8a" />
              </div>
              <div className="field">
                <label>系统要求说明（展示在官网卡片）</label>
                <input value={minOS} onChange={(e) => setMinOS(e.target.value)} placeholder="Windows 10 / 11 (64位)" />
              </div>
            </div>

            <div
              style={{
                background: 'var(--bg)',
                border: '1px dashed var(--border)',
                borderRadius: 10,
                padding: '12px 14px',
                marginBottom: 13,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
              }}
            >
              <div style={{ fontSize: 12.5 }}>
                <strong>直接上传安装包文件</strong>（自动托管并计算 SHA256 与体积）
                <div style={{ color: 'var(--muted)', fontSize: 11.5, marginTop: 2 }}>
                  支持 .exe / .msi / .dmg / .apk / .hap / .zip（最大 250MB），或直接在下方填 CDN / 商店链接
                </div>
              </div>
              <label className="btn btn-sm" style={{ cursor: 'pointer', flexShrink: 0 }}>
                <Upload size={13} /> {uploading ? '上传中...' : '选择文件'}
                <input
                  type="file"
                  accept=".exe,.msi,.dmg,.pkg,.apk,.ipa,.hap,.zip,.gz"
                  style={{ display: 'none' }}
                  disabled={uploading}
                  onChange={(e) => void handleFileUpload(e)}
                />
              </label>
            </div>

            <div className="field">
              <label>安装包下载地址 *</label>
              <input
                value={downloadUrl}
                onChange={(e) => setDownloadUrl(e.target.value)}
                placeholder="https://dl.your-domain.com/... 或上传后自动生成"
                required
              />
            </div>

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>安装包文件名</label>
                <input value={fileName} onChange={(e) => setFileName(e.target.value)} placeholder="SwiftBird-1.1.0-arm64.apk" />
              </div>
              <div className="field">
                <label>SHA256 校验值（选填，商店分发可留空）</label>
                <input value={sha256} onChange={(e) => setSha256(e.target.value)} placeholder="上传文件时自动填充" />
              </div>
            </div>

            <div className="field">
              <label>更新日志（展示在官网与客户端弹窗）</label>
              <textarea
                rows={3}
                value={changelog}
                onChange={(e) => setChangelog(e.target.value)}
                placeholder="用简短直白的话说明本次修复或新增体验"
              />
            </div>

            <div style={{ display: 'flex', gap: 20, marginBottom: 16, fontSize: 13 }}>
              <label style={{ display: 'flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                <input type="checkbox" checked={published} onChange={(e) => setPublished(e.target.checked)} />
                立即发布并同步至官网
              </label>
              <label style={{ display: 'flex', alignItems: 'center', gap: 6, cursor: 'pointer' }}>
                <input type="checkbox" checked={forceUpdate} onChange={(e) => setForceUpdate(e.target.checked)} />
                客户端强制更新
              </label>
            </div>

            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="btn" onClick={() => setShowModal(false)}>取消</button>
              <button type="submit" className="btn btn-primary" disabled={uploading}>
                {editingId ? '保存修改' : '确认发布'}
              </button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}
