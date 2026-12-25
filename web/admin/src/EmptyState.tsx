import React from 'react';

export type EmptyVariant = 'radar' | 'orders' | 'tickets' | 'servers' | 'chart' | 'search' | 'shield';

interface EmptyStateProps {
  variant?: EmptyVariant;
  title: string;
  description?: string;
  action?: React.ReactNode;
  compact?: boolean;
}

function Illustration({ variant, compact }: { variant: EmptyVariant; compact?: boolean }) {
  const size = compact ? 64 : 88;
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 96 96"
      fill="none"
      aria-hidden="true"
      className="empty-state-svg"
    >
      <defs>
        <radialGradient id={`esGlow-${variant}`} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor="#00d1ff" stopOpacity="0.22" />
          <stop offset="70%" stopColor="#2563eb" stopOpacity="0.06" />
          <stop offset="100%" stopColor="#080d17" stopOpacity="0" />
        </radialGradient>
        <linearGradient id={`esStroke-${variant}`} x1="18" y1="18" x2="78" y2="78" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#38bdf8" />
          <stop offset="100%" stopColor="#3b82f6" />
        </linearGradient>
      </defs>

      <circle cx="48" cy="48" r="44" fill={`url(#esGlow-${variant})`} />
      <circle cx="48" cy="48" r="35" stroke="rgba(139,157,184,0.16)" strokeDasharray="3 4" />

      {variant === 'radar' && (
        <>
          <circle cx="48" cy="48" r="24" stroke="rgba(56,189,248,0.28)" strokeWidth="1.5" />
          <circle cx="48" cy="48" r="13" stroke="rgba(56,189,248,0.42)" strokeWidth="1.5" />
          <path d="M48 48 L67 34 A24 24 0 0 1 72 48 Z" fill="rgba(0,209,255,0.22)" />
          <line x1="48" y1="22" x2="48" y2="74" stroke="rgba(139,157,184,0.2)" strokeWidth="1" />
          <line x1="22" y1="48" x2="74" y2="48" stroke="rgba(139,157,184,0.2)" strokeWidth="1" />
          <circle cx="48" cy="48" r="4" fill="#00d1ff" />
          <circle cx="62" cy="38" r="2.5" fill="#86efac" />
        </>
      )}

      {variant === 'orders' && (
        <>
          <rect x="27" y="21" width="42" height="54" rx="7" fill="#101a2e" stroke={`url(#esStroke-${variant})`} strokeWidth="1.6" />
          <line x1="35" y1="34" x2="61" y2="34" stroke="rgba(148,163,184,0.45)" strokeWidth="2.5" strokeLinecap="round" />
          <line x1="35" y1="44" x2="54" y2="44" stroke="rgba(148,163,184,0.3)" strokeWidth="2.5" strokeLinecap="round" />
          <line x1="35" y1="54" x2="48" y2="54" stroke="rgba(148,163,184,0.25)" strokeWidth="2.5" strokeLinecap="round" />
          <circle cx="62" cy="61" r="11" fill="#0c1526" stroke="#00d1ff" strokeWidth="1.6" />
          <path d="M58.5 61 L61 63.5 L65.8 58.5" stroke="#00d1ff" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}

      {variant === 'tickets' && (
        <>
          <rect x="22" y="28" width="52" height="36" rx="8" fill="#101a2e" stroke={`url(#esStroke-${variant})`} strokeWidth="1.6" />
          <path d="M24 33 L48 50 L72 33" stroke="#38bdf8" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
          <circle cx="68" cy="28" r="7" fill="#0c1526" stroke="#22c55e" strokeWidth="1.6" />
          <path d="M65.5 28 L67.2 29.8 L70.8 26.2" stroke="#22c55e" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}

      {variant === 'servers' && (
        <>
          <rect x="24" y="25" width="48" height="17" rx="5" fill="#101a2e" stroke={`url(#esStroke-${variant})`} strokeWidth="1.5" />
          <rect x="24" y="48" width="48" height="17" rx="5" fill="#101a2e" stroke="rgba(139,157,184,0.4)" strokeWidth="1.5" />
          <circle cx="33" cy="33.5" r="2.5" fill="#00d1ff" />
          <circle cx="33" cy="56.5" r="2.5" fill="#64748b" />
          <line x1="42" y1="33.5" x2="63" y2="33.5" stroke="rgba(148,163,184,0.45)" strokeWidth="2.2" strokeLinecap="round" />
          <line x1="42" y1="56.5" x2="58" y2="56.5" stroke="rgba(148,163,184,0.28)" strokeWidth="2.2" strokeLinecap="round" />
          <path d="M48 65 V73 M38 73 H58" stroke="rgba(56,189,248,0.5)" strokeWidth="1.6" strokeLinecap="round" />
        </>
      )}

      {variant === 'chart' && (
        <>
          <rect x="21" y="24" width="54" height="46" rx="7" fill="#101a2e" stroke="rgba(139,157,184,0.35)" strokeWidth="1.4" />
          <line x1="29" y1="60" x2="67" y2="60" stroke="rgba(139,157,184,0.25)" strokeWidth="1.3" />
          <rect x="31" y="48" width="6" height="12" rx="2" fill="rgba(56,189,248,0.28)" />
          <rect x="41" y="41" width="6" height="19" rx="2" fill="rgba(56,189,248,0.45)" />
          <rect x="51" y="45" width="6" height="15" rx="2" fill="rgba(56,189,248,0.32)" />
          <rect x="61" y="34" width="6" height="26" rx="2" fill="#00d1ff" fillOpacity="0.65" />
          <path d="M32 42 L44 35 L54 39 L64 29" stroke="#38bdf8" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" strokeDasharray="3 3" />
        </>
      )}

      {variant === 'search' && (
        <>
          <circle cx="44" cy="44" r="17" fill="#101a2e" stroke={`url(#esStroke-${variant})`} strokeWidth="2" />
          <line x1="56.5" y1="56.5" x2="70" y2="70" stroke="#38bdf8" strokeWidth="3.2" strokeLinecap="round" />
          <line x1="38" y1="44" x2="50" y2="44" stroke="rgba(148,163,184,0.55)" strokeWidth="2" strokeLinecap="round" />
        </>
      )}

      {variant === 'shield' && (
        <>
          <path
            d="M48 20 L70 29 V47 C70 61 60.5 70.5 48 75 C35.5 70.5 26 61 26 47 V29 Z"
            fill="#101a2e"
            stroke={`url(#esStroke-${variant})`}
            strokeWidth="1.7"
            strokeLinejoin="round"
          />
          <path d="M39.5 48 L45.5 54 L57.5 41" stroke="#22c55e" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}
    </svg>
  );
}

export function EmptyState({ variant = 'servers', title, description, action, compact = false }: EmptyStateProps) {
  return (
    <div className={`empty-state ${compact ? 'empty-state-compact' : ''}`}>
      <Illustration variant={variant} compact={compact} />
      <div className="empty-state-title">{title}</div>
      {description && <div className="empty-state-desc">{description}</div>}
      {action && <div className="empty-state-action">{action}</div>}
    </div>
  );
}

export function TableEmptyRow({
  colSpan,
  variant = 'servers',
  title,
  description,
  action,
  compact = true,
}: EmptyStateProps & { colSpan: number }) {
  return (
    <tr className="empty-table-row">
      <td colSpan={colSpan}>
        <EmptyState
          variant={variant}
          title={title}
          description={description}
          action={action}
          compact={compact}
        />
      </td>
    </tr>
  );
}
