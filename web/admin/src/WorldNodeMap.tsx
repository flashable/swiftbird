import React, { useMemo, useState } from 'react';
import { SlidersHorizontal } from 'lucide-react';
import type { NodeAnalyticsItem, RegionAnalyticsItem, UserLocationItem } from '@swiftbird/shared-types';
import { EmptyState } from './EmptyState';
import { nodeStatusMeta } from './uiHelpers';

interface Props {
  regions: RegionAnalyticsItem[];
  nodes: NodeAnalyticsItem[];
  userLocations?: UserLocationItem[];
  onQuickEditNode: (node: NodeAnalyticsItem) => void;
  formatBytes: (bytes: number) => string;
}

type MapMetric = 'nodes' | 'traffic' | 'latency';

const MAP_W = 1000;
const MAP_H = 460;
// Tighter lon/lat bounds so inhabited continents fill the canvas without wide empty oceans
const LON_MIN = -168;
const LON_MAX = 180;
const LAT_MIN = -52;
const LAT_MAX = 74;

function project(lon: number, lat: number): [number, number] {
  const clampedLon = Math.max(LON_MIN, Math.min(LON_MAX, lon));
  const x = ((clampedLon - LON_MIN) / (LON_MAX - LON_MIN)) * MAP_W;
  const clampedLat = Math.max(LAT_MIN, Math.min(LAT_MAX, lat));
  const y = ((LAT_MAX - clampedLat) / (LAT_MAX - LAT_MIN)) * MAP_H;
  return [Number(x.toFixed(1)), Number(y.toFixed(1))];
}

function polyToPath(coords: [number, number][]): string {
  return (
    coords
      .map(([lon, lat], idx) => {
        const [x, y] = project(lon, lat);
        return `${idx === 0 ? 'M' : 'L'}${x},${y}`;
      })
      .join(' ') + ' Z'
  );
}

// Simplified offline world landmass polygons in [lon, lat] so node markers align 1:1 with coastlines.
const CONTINENT_POLYGONS: [number, number][][] = [
  // North America
  [
    [-168, 66], [-162, 70], [-140, 70], [-125, 70], [-110, 68], [-95, 68], [-82, 64],
    [-78, 53], [-66, 60], [-56, 52], [-64, 45], [-70, 42], [-75, 36], [-81, 25],
    [-84, 30], [-97, 26], [-96, 19], [-87, 21], [-83, 10], [-78, 8], [-85, 11],
    [-93, 15], [-105, 20], [-110, 24], [-115, 32], [-124, 40], [-125, 49], [-136, 58],
    [-150, 60], [-162, 55],
  ],
  // Greenland
  [[-52, 60], [-42, 60], [-22, 70], [-18, 77], [-45, 77], [-62, 76], [-56, 68]],
  // South America
  [
    [-78, 9], [-72, 12], [-62, 10], [-50, 2], [-35, -6], [-38, -14], [-42, -23],
    [-49, -28], [-54, -35], [-65, -42], [-68, -54], [-74, -52], [-72, -37], [-71, -18],
    [-81, -5], [-79, 2],
  ],
  // Europe
  [
    [-9, 37], [-9, 43], [-2, 43], [-5, 48], [2, 51], [8, 54], [10, 57], [5, 61],
    [14, 68], [28, 71], [40, 67], [44, 60], [60, 60], [60, 50], [48, 46], [38, 45],
    [29, 41], [23, 37], [19, 41], [14, 46], [16, 40], [12, 41], [8, 44], [3, 42], [-5, 36],
  ],
  // UK & Ireland
  [[-6, 50], [1, 51], [-1, 58], [-6, 57]],
  // Africa
  [
    [-17, 15], [-13, 28], [-6, 35], [10, 37], [12, 33], [24, 32], [32, 31], [38, 22],
    [43, 12], [51, 11], [42, 0], [40, -11], [35, -24], [28, -33], [18, -34], [14, -22],
    [12, -6], [9, 4], [2, 6], [-8, 5], [-16, 11],
  ],
  // Madagascar
  [[44, -25], [47, -25], [50, -15], [49, -12], [44, -18]],
  // Asia
  [
    [27, 41], [40, 42], [49, 40], [54, 45], [60, 50], [60, 68], [75, 72], [105, 76],
    [135, 72], [168, 67], [174, 63], [162, 55], [142, 55], [136, 44], [130, 39],
    [129, 35], [126, 37], [124, 40], [120, 39], [122, 31], [120, 24], [114, 22],
    [108, 21], [109, 12], [104, 10], [100, 14], [103, 1], [100, 6], [96, 16],
    [90, 22], [85, 19], [77, 8], [72, 20], [67, 25], [57, 25], [50, 29], [59, 22],
    [52, 16], [44, 13], [36, 28], [35, 36], [27, 37],
  ],
  // Japan
  [[130, 31], [136, 34], [141, 36], [142, 41], [145, 44], [141, 45], [139, 39], [134, 35], [129, 33]],
  // Taiwan
  [[120.2, 22.0], [121.9, 25.2], [121.1, 25.2], [120.1, 23.0]],
  // Philippines
  [[120, 18], [122, 18], [126, 7], [122, 6], [120, 14]],
  // Sumatra / Java / Borneo / Indonesia (simplified)
  [[95, 5], [105, -5], [104, -6], [95, 3]],
  [[106, -6], [118, -8], [118, -9], [106, -7]],
  [[109, 1], [117, 6], [119, 1], [115, -4], [110, -3]],
  [[120, -1], [125, 1], [122, -5], [119, -4]],
  [[131, -2], [141, -3], [150, -10], [143, -9], [132, -4]],
  // Australia
  [
    [114, -22], [122, -17], [131, -12], [136, -12], [142, -11], [149, -20], [153, -28],
    [150, -37], [140, -38], [131, -32], [115, -34], [113, -26],
  ],
  // New Zealand
  [[167, -46], [174, -41], [178, -37], [174, -35], [172, -41], [168, -45]],
  // Sri Lanka
  [[79.8, 9.6], [81.8, 7.2], [80.5, 6.0], [79.8, 7.5]],
];

const LAND_PATHS = CONTINENT_POLYGONS.map(polyToPath);
const LAT_GRID = [-40, -20, 0, 20, 40, 60];
const LON_GRID = [-120, -60, 0, 60, 120];

function statusColor(status: string): string {
  switch (status) {
    case 'online':
      return '#22c55e';
    case 'degraded':
      return '#f59e0b';
    case 'maintenance':
      return '#00d1ff';
    default:
      return '#ef4444';
  }
}

export function WorldNodeMap({ regions, nodes, userLocations = [], onQuickEditNode, formatBytes }: Props) {
  const [metric, setMetric] = useState<MapMetric>('nodes');
  const [showUsers, setShowUsers] = useState<boolean>(true);
  const [selectedCode, setSelectedCode] = useState<string | null>(null);
  const [hoverCode, setHoverCode] = useState<string | null>(null);
  const [selectedUserKey, setSelectedUserKey] = useState<string | null>(null);
  const [hoverUserKey, setHoverUserKey] = useState<string | null>(null);

  const nodeByUid = useMemo(() => {
    const m = new Map<string, NodeAnalyticsItem>();
    for (const n of nodes) m.set(n.node_uid, n);
    return m;
  }, [nodes]);

  const totalUserDevices = useMemo(
    () => userLocations.reduce((acc, u) => acc + u.device_count, 0),
    [userLocations],
  );
  const activeUserKey = hoverUserKey || selectedUserKey;
  const activeUserLoc = useMemo(
    () => (activeUserKey ? userLocations.find((u) => u.key === activeUserKey) || null : null),
    [userLocations, activeUserKey],
  );

  const maxTraffic = useMemo(() => {
    return Math.max(1, ...regions.map((r) => r.range_traffic_bytes || r.monthly_traffic_used_bytes || 0));
  }, [regions]);

  const maxNodes = useMemo(() => Math.max(1, ...regions.map((r) => r.node_count)), [regions]);

  const activeCode = hoverCode || selectedCode || regions[0]?.country_code || null;
  const activeRegion = useMemo(
    () => regions.find((r) => r.country_code === activeCode) || null,
    [regions, activeCode],
  );
  const activeNodes = useMemo(
    () => (activeCode ? nodes.filter((n) => n.country_code === activeCode) : []),
    [nodes, activeCode],
  );

  function markerRadius(r: RegionAnalyticsItem): number {
    if (metric === 'traffic') {
      const val = r.range_traffic_bytes || r.monthly_traffic_used_bytes || 0;
      return 4 + Math.sqrt(val / maxTraffic) * 3.8;
    }
    if (metric === 'latency') {
      if (!r.avg_latency_ms) return 4.5;
      return Math.max(4.2, Math.min(7.5, 8.2 - r.avg_latency_ms / 75));
    }
    return 4.2 + Math.sqrt(r.node_count / maxNodes) * 2.2 + Math.min(1.6, r.online_users * 0.05);
  }

  function markerColor(r: RegionAnalyticsItem): string {
    if (metric === 'latency') {
      if (!r.avg_latency_ms) return '#64748b';
      if (r.avg_latency_ms <= 80) return '#22c55e';
      if (r.avg_latency_ms <= 160) return '#f59e0b';
      return '#ef4444';
    }
    return statusColor(r.primary_status);
  }

  return (
    <div className="card analytics-map-card">
      <div className="card-header" style={{ marginBottom: 10 }}>
        <h3 style={{ margin: 0, fontSize: 14.5 }}>全球节点分布</h3>
        <div className="chip-bar" style={{ marginBottom: 0, gap: 4 }}>
          <button
            type="button"
            className={`chip ${metric === 'nodes' ? 'active' : ''}`}
            style={{ padding: '2px 9px', fontSize: 11.5 }}
            onClick={() => setMetric('nodes')}
          >
            状态
          </button>
          <button
            type="button"
            className={`chip ${metric === 'traffic' ? 'active' : ''}`}
            style={{ padding: '2px 9px', fontSize: 11.5 }}
            onClick={() => setMetric('traffic')}
          >
            流量
          </button>
          <button
            type="button"
            className={`chip ${metric === 'latency' ? 'active' : ''}`}
            style={{ padding: '2px 9px', fontSize: 11.5 }}
            onClick={() => setMetric('latency')}
          >
            延迟
          </button>
          <button
            type="button"
            className={`chip ${showUsers ? 'active' : ''}`}
            style={{ padding: '2px 9px', fontSize: 11.5, borderColor: showUsers ? '#e879f9' : undefined, color: showUsers ? '#f5d0fe' : undefined }}
            onClick={() => setShowUsers((v) => !v)}
          >
            用户 ({totalUserDevices})
          </button>
        </div>
      </div>

      <div className="world-map-wrap">
        <svg viewBox={`0 0 ${MAP_W} ${MAP_H}`} className="world-map-svg" role="img" aria-label="全球节点分布地图">
          <defs>
            <radialGradient id="sbOcean" cx="65%" cy="42%" r="68%">
              <stop offset="0%" stopColor="#12233c" />
              <stop offset="100%" stopColor="#070d18" />
            </radialGradient>
          </defs>
          <rect x={0} y={0} width={MAP_W} height={MAP_H} fill="url(#sbOcean)" rx={10} />

          {/* Graticule */}
          {LAT_GRID.map((lat) => {
            const [, y] = project(0, lat);
            return (
              <line
                key={`lat-${lat}`}
                x1={0}
                y1={y}
                x2={MAP_W}
                y2={y}
                stroke={lat === 0 ? 'rgba(0, 209, 255, 0.14)' : 'rgba(139, 157, 184, 0.08)'}
                strokeDasharray={lat === 0 ? '4 4' : '2 6'}
              />
            );
          })}
          {LON_GRID.map((lon) => {
            const [x] = project(lon, 0);
            return (
              <line
                key={`lon-${lon}`}
                x1={x}
                y1={0}
                x2={x}
                y2={MAP_H}
                stroke="rgba(139, 157, 184, 0.08)"
                strokeDasharray="2 6"
              />
            );
          })}

          {/* Continents */}
          {LAND_PATHS.map((d, i) => (
            <path
              key={i}
              d={d}
              fill="#192942"
              stroke="rgba(100, 145, 200, 0.34)"
              strokeWidth={1}
              strokeLinejoin="round"
            />
          ))}

          {/* Region markers */}
          {regions.map((r) => {
            const [cx, cy] = project(r.lon, r.lat);
            const rad = markerRadius(r);
            const col = markerColor(r);
            const isSelected = activeCode === r.country_code;
            const showPulse = r.online_node_count > 0;
            // Offset label neatly to avoid HK/TW/SG/JP crowding
            const gap = rad + 5;
            const labelDx = r.country_code === 'HK' ? -gap : gap;
            const labelAnchor = r.country_code === 'HK' ? 'end' : 'start';
            const labelDy = r.country_code === 'SG' ? 6 : r.country_code === 'JP' ? -3 : 3.5;
            return (
              <g
                key={r.country_code}
                className="map-marker"
                style={{ cursor: 'pointer' }}
                onMouseEnter={() => setHoverCode(r.country_code)}
                onMouseLeave={() => setHoverCode(null)}
                onClick={() => {
                  setSelectedUserKey(null);
                  setSelectedCode(r.country_code);
                }}
              >
                {/* Generous invisible hit area so compact markers stay easy to hover/click */}
                <circle cx={cx} cy={cy} r={Math.max(12, rad + 6)} fill="transparent" />
                {showPulse && (
                  <circle cx={cx} cy={cy} r={rad + 3.5} fill={col} opacity={0.2} className="map-pulse" />
                )}
                {isSelected && (
                  <circle cx={cx} cy={cy} r={rad + 2.6} fill="none" stroke="#ffffff" strokeWidth={1.3} opacity={0.9} />
                )}
                <circle cx={cx} cy={cy} r={rad} fill={col} fillOpacity={0.92} stroke="#070d18" strokeWidth={1.1} />
                <text
                  x={cx + labelDx}
                  y={cy + labelDy}
                  textAnchor={labelAnchor}
                  fontSize={10.5}
                  fontWeight={isSelected ? 700 : 500}
                  fill={isSelected ? '#ffffff' : '#cbd5e1'}
                  style={{ paintOrder: 'stroke', stroke: '#070d18', strokeWidth: 2.6, pointerEvents: 'none' }}
                >
                  {r.country_name} ({r.node_count})
                </text>
              </g>
            );
          })}
          {/* Online user → node connection arcs */}
          {showUsers &&
            userLocations.flatMap((u) => {
              if (!u.connected_nodes || u.connected_nodes.length === 0) return [];
              const [ux, uy] = project(u.lon, u.lat);
              return u.connected_nodes.map((uid) => {
                const targetNode = nodeByUid.get(uid);
                if (!targetNode) return null;
                const [nx, ny] = project(targetNode.lon, targetNode.lat);
                const mx = (ux + nx) / 2;
                const my = Math.min(uy, ny) - Math.min(80, Math.abs(nx - ux) * 0.18 + 20);
                return (
                  <path
                    key={`arc-${u.key}-${uid}`}
                    d={`M${ux},${uy} Q${mx},${my} ${nx},${ny}`}
                    fill="none"
                    stroke="#e879f9"
                    strokeWidth={1.3}
                    strokeDasharray="4 4"
                    opacity={0.55}
                    style={{ pointerEvents: 'none' }}
                  />
                );
              });
            })}

          {/* Real user location markers (online magenta / recent violet) */}
          {showUsers &&
            userLocations.map((u) => {
              const [ux, uy] = project(u.lon, u.lat);
              const isOnline = u.online_count > 0;
              const col = isOnline ? '#e879f9' : '#a78bfa';
              const isSel = activeUserKey === u.key;
              const size = Math.min(7, 4 + Math.sqrt(u.device_count) * 1.1);
              return (
                <g
                  key={`user-${u.key}`}
                  style={{ cursor: 'pointer' }}
                  onMouseEnter={() => setHoverUserKey(u.key)}
                  onMouseLeave={() => setHoverUserKey(null)}
                  onClick={() => {
                    setSelectedUserKey(u.key);
                  }}
                >
                  <circle cx={ux} cy={uy} r={12} fill="transparent" />
                  {isOnline && (
                    <circle cx={ux} cy={uy} r={size + 4.5} fill={col} opacity={0.22} className="map-pulse" />
                  )}
                  <polygon
                    points={`${ux},${uy - size} ${ux + size},${uy} ${ux},${uy + size} ${ux - size},${uy}`}
                    fill={col}
                    stroke={isSel ? '#ffffff' : '#070d18'}
                    strokeWidth={isSel ? 1.6 : 1.1}
                  />
                  <text
                    x={ux}
                    y={uy + size + 11}
                    textAnchor="middle"
                    fontSize={9.5}
                    fontWeight={isSel ? 700 : 500}
                    fill={isSel ? '#ffffff' : '#e9d5ff'}
                    style={{ paintOrder: 'stroke', stroke: '#070d18', strokeWidth: 2.5, pointerEvents: 'none' }}
                  >
                    {u.city} ({u.device_count})
                  </text>
                </g>
              );
            })}
        </svg>

        <div className="map-legend">
          {metric === 'latency' ? (
            <>
              <span><i style={{ background: '#22c55e' }} /> ≤ 80 ms</span>
              <span><i style={{ background: '#f59e0b' }} /> 81–160 ms</span>
              <span><i style={{ background: '#ef4444' }} /> &gt; 160 ms</span>
              <span><i style={{ background: '#64748b' }} /> 未探测</span>
            </>
          ) : (
            <>
              <span><i style={{ background: '#22c55e' }} /> 在线</span>
              <span><i style={{ background: '#f59e0b' }} /> 预警降权</span>
              <span><i style={{ background: '#00d1ff' }} /> 维护中</span>
              <span><i style={{ background: '#ef4444' }} /> 离线</span>
            </>
          )}
          {showUsers && (
            <>
              <span><i style={{ background: '#e879f9', transform: 'rotate(45deg)', borderRadius: 1 }} /> 在线用户</span>
              <span><i style={{ background: '#a78bfa', transform: 'rotate(45deg)', borderRadius: 1 }} /> 近期用户</span>
            </>
          )}
        </div>
      </div>

      {/* Selected user location or region summary strip */}
      {showUsers && activeUserLoc ? (
        <div className="map-detail-bar">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
            <div style={{ fontSize: 12.5, color: 'var(--muted)', display: 'flex', gap: 12, flexWrap: 'wrap', alignItems: 'center' }}>
              <strong style={{ color: '#f5d0fe', fontSize: 13 }}>
                用户位置 · {activeUserLoc.country_name} {activeUserLoc.city}
              </strong>
              <span>在线 {activeUserLoc.online_count} / 设备 {activeUserLoc.device_count}</span>
              <span>账号 {activeUserLoc.user_count}</span>
              {activeUserLoc.platforms && activeUserLoc.platforms.length > 0 && (
                <span>端：{activeUserLoc.platforms.join(' / ')}</span>
              )}
              {activeUserLoc.sample_ip && <span className="mono">{activeUserLoc.sample_ip}</span>}
              {activeUserLoc.connected_nodes && activeUserLoc.connected_nodes.length > 0 && (
                <span>连接节点：{activeUserLoc.connected_nodes.join(', ')}</span>
              )}
            </div>
            <button
              type="button"
              className="chip"
              style={{ padding: '2px 8px', fontSize: 11.5 }}
              onClick={() => setSelectedUserKey(null)}
            >
              返回节点详情
            </button>
          </div>
        </div>
      ) : activeRegion ? (
        <div className="map-detail-bar">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
            <div style={{ fontSize: 12.5, color: 'var(--muted)', display: 'flex', gap: 12, flexWrap: 'wrap', alignItems: 'center' }}>
              <strong style={{ color: 'var(--text)', fontSize: 13 }}>{activeRegion.country_name}</strong>
              <span>在线 {activeRegion.online_node_count}/{activeRegion.node_count}</span>
              <span>月流量 {formatBytes(activeRegion.monthly_traffic_used_bytes)}</span>
              <span>延迟 {activeRegion.avg_latency_ms ? `${activeRegion.avg_latency_ms} ms` : '-'}</span>
            </div>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
              {activeNodes.map((n) => {
                const st = nodeStatusMeta(n.status);
                return (
                  <button
                    key={n.id}
                    type="button"
                    className="map-node-pill"
                    style={{ cursor: 'pointer' }}
                    onClick={() => onQuickEditNode(n)}
                  >
                    <span className={`badge ${st.cls}`} style={{ fontSize: 10 }}>{st.label}</span>
                    <span style={{ fontSize: 12 }}>{n.name}</span>
                    <SlidersHorizontal size={11} color="var(--muted)" />
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      ) : (
        <EmptyState
          variant="servers"
          compact
          title="地图上暂无节点"
          description="前往「VPS 货源池」或「节点与防封」添加节点后，全球分布气泡将自动点亮。"
        />
      )}
    </div>
  );
}
