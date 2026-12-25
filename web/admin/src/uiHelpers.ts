export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
  onConfirm: () => Promise<void> | void;
}

export type NotifyFn = (msg: string, kind?: 'ok' | 'error') => void;

export const ROUTE_LABELS: Record<string, string> = {
  cn2_gia: 'CN2 GIA',
  as9929: 'AS9929',
  cmin2: 'CMIN2',
  bgp: '优质 BGP',
  iplc: '合规专线',
  standard: '普通国际',
};

export function nodeStatusMeta(status: string): { label: string; cls: string } {
  switch (status) {
    case 'online':
      return { label: '在线', cls: 'badge-ok' };
    case 'degraded':
      return { label: '流量预警降权', cls: 'badge-warn' };
    case 'maintenance':
      return { label: '维护中', cls: 'badge-info' };
    case 'offline':
      return { label: '已离线', cls: 'badge-danger' };
    default:
      return { label: status || '未知', cls: 'badge-warn' };
  }
}

export function userRoleLabel(role: string): string {
  switch (role) {
    case 'admin':
      return '管理员';
    case 'agent':
      return '渠道代理';
    case 'user':
      return '普通用户';
    default:
      return role || '用户';
  }
}

export function userStatusMeta(status: string): { label: string; cls: string } {
  if (status === 'banned') return { label: '已封禁', cls: 'badge-danger' };
  return { label: '正常', cls: 'badge-ok' };
}

export function orderStatusMeta(status: string): { label: string; cls: string } {
  switch (status) {
    case 'provisioned':
      return { label: '已发货', cls: 'badge-ok' };
    case 'paid':
      return { label: '已支付', cls: 'badge-info' };
    case 'pending':
      return { label: '待支付', cls: 'badge-warn' };
    case 'refunded':
      return { label: '已退款', cls: 'badge-danger' };
    case 'disputed':
      return { label: '争议中', cls: 'badge-danger' };
    default:
      return { label: status || '未知', cls: 'badge-warn' };
  }
}

export function ticketStatusMeta(status: string): { label: string; cls: string } {
  switch (status) {
    case 'open':
      return { label: '待回复', cls: 'badge-warn' };
    case 'answered':
      return { label: '已回复', cls: 'badge-ok' };
    case 'closed':
      return { label: '已结单', cls: 'badge-info' };
    default:
      return { label: status || '未知', cls: 'badge-warn' };
  }
}

export function withdrawalStatusMeta(status: string): { label: string; cls: string } {
  switch (status) {
    case 'pending':
      return { label: '待审核', cls: 'badge-warn' };
    case 'approved':
      return { label: '已批准', cls: 'badge-info' };
    case 'paid':
      return { label: '已打款', cls: 'badge-ok' };
    case 'rejected':
      return { label: '已驳回', cls: 'badge-danger' };
    default:
      return { label: status || '未知', cls: 'badge-warn' };
  }
}

export function formatExpireCountdown(expireAt?: string | null): { text: string; tone: 'muted' | 'warn' | 'danger' } {
  if (!expireAt) return { text: '未设到期', tone: 'muted' };
  const ms = new Date(expireAt).getTime() - Date.now();
  const days = Math.ceil(ms / (24 * 60 * 60 * 1000));
  if (days <= 0) return { text: '已到期', tone: 'danger' };
  if (days <= 7) return { text: `剩 ${days} 天到期`, tone: 'warn' };
  return { text: `剩 ${days} 天`, tone: 'muted' };
}

export function patternTypeLabel(pt: string): string {
  switch (pt) {
    case 'protocol':
      return '协议';
    case 'port':
      return '端口';
    case 'domain_suffix':
      return '域名后缀';
    case 'ip_cidr':
      return 'IP 网段';
    default:
      return pt;
  }
}
