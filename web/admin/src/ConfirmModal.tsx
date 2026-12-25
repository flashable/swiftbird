import React, { useState } from 'react';
import { AlertTriangle } from 'lucide-react';
import type { ConfirmOptions } from './uiHelpers';

interface Props {
  options: ConfirmOptions | null;
  onClose: () => void;
}

export function ConfirmModal({ options, onClose }: Props) {
  const [busy, setBusy] = useState(false);

  if (!options) return null;

  async function handleConfirm() {
    if (!options) return;
    setBusy(true);
    try {
      await options.onConfirm();
      onClose();
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="modal-backdrop" onClick={() => !busy && onClose()}>
      <div className="modal-card" style={{ maxWidth: 440 }} onClick={(e) => e.stopPropagation()}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
          <div
            style={{
              width: 34,
              height: 34,
              borderRadius: 10,
              display: 'grid',
              placeItems: 'center',
              background: options.danger ? 'rgba(239, 68, 68, 0.16)' : 'var(--accent-dim)',
              color: options.danger ? '#fca5a5' : 'var(--accent)',
              flexShrink: 0,
            }}
          >
            <AlertTriangle size={18} />
          </div>
          <h3 style={{ margin: 0, fontSize: 16 }}>{options.title}</h3>
        </div>
        <p style={{ margin: '0 0 18px', fontSize: 13.5, lineHeight: 1.65, color: 'var(--muted)' }}>
          {options.message}
        </p>
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
          <button type="button" className="btn" disabled={busy} onClick={onClose}>
            取消
          </button>
          <button
            type="button"
            className={`btn ${options.danger ? 'btn-danger' : 'btn-primary'}`}
            disabled={busy}
            onClick={() => void handleConfirm()}
          >
            {busy ? '处理中...' : options.confirmLabel || '确认执行'}
          </button>
        </div>
      </div>
    </div>
  );
}
