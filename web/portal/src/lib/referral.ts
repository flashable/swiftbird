export const REF_STORAGE_KEY = 'sb_ref_code';
export const REF_TS_KEY = 'sb_ref_ts';
export const REF_COOKIE_NAME = 'sb_ref';
const REF_TTL_MS = 60 * 24 * 60 * 60 * 1000; // 60 days
const REF_PATTERN = /^[A-Za-z0-9_-]{3,40}$/;

function readCookie(name: string): string | null {
  if (typeof document === 'undefined') return null;
  const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const match = document.cookie.match(new RegExp(`(?:^|;\\s*)${escaped}=([^;]+)`));
  return match ? decodeURIComponent(match[1]) : null;
}

export function captureReferralFromURL(): string | null {
  if (typeof window === 'undefined') return null;
  try {
    const params = new URLSearchParams(window.location.search);
    const raw = (params.get('ref') || params.get('via') || params.get('invite') || '').trim();
    if (!raw || !REF_PATTERN.test(raw)) {
      return getStoredReferral();
    }
    const normalized = raw.toUpperCase();
    window.localStorage.setItem(REF_STORAGE_KEY, normalized);
    window.localStorage.setItem(REF_TS_KEY, String(Date.now()));
    const maxAgeSec = Math.floor(REF_TTL_MS / 1000);
    const secure = window.location.protocol === 'https:' ? '; Secure' : '';
    document.cookie = `${REF_COOKIE_NAME}=${encodeURIComponent(normalized)}; max-age=${maxAgeSec}; path=/; SameSite=Lax${secure}`;
    return normalized;
  } catch {
    return null;
  }
}

export function getStoredReferral(): string | null {
  if (typeof window === 'undefined') return null;
  try {
    const saved = (window.localStorage.getItem(REF_STORAGE_KEY) || '').trim();
    const ts = Number(window.localStorage.getItem(REF_TS_KEY) || '0');
    if (saved && REF_PATTERN.test(saved) && ts > 0 && Date.now() - ts <= REF_TTL_MS) {
      return saved;
    }
    const cookieVal = (readCookie(REF_COOKIE_NAME) || '').trim();
    if (cookieVal && REF_PATTERN.test(cookieVal)) {
      return cookieVal.toUpperCase();
    }
    return null;
  } catch {
    return null;
  }
}
