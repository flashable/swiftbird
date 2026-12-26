'use client';

import { useCallback, useEffect, useState } from 'react';
import { DICT, LOCALE_STORAGE_KEY, detectInitialLocale, type Locale } from './i18n';

const LOCALE_EVENT = 'sb-portal-locale-change';

export function usePortalLocale(pageTitle?: Partial<Record<Locale, string>>) {
  const [locale, setLocaleState] = useState<Locale>('en');

  const syncDocument = useCallback(
    (next: Locale) => {
      document.documentElement.lang = next === 'zh' ? 'zh-CN' : 'en';
      if (pageTitle?.[next]) {
        document.title = pageTitle[next]!;
      }
    },
    [pageTitle],
  );

  useEffect(() => {
    const initial = detectInitialLocale();
    setLocaleState(initial);
    syncDocument(initial);

    const onLocaleChange = () => {
      const latest = detectInitialLocale();
      setLocaleState(latest);
      syncDocument(latest);
    };
    window.addEventListener(LOCALE_EVENT, onLocaleChange);
    window.addEventListener('storage', onLocaleChange);
    return () => {
      window.removeEventListener(LOCALE_EVENT, onLocaleChange);
      window.removeEventListener('storage', onLocaleChange);
    };
  }, [syncDocument]);

  const setLocale = useCallback(
    (next: Locale) => {
      setLocaleState(next);
      try {
        window.localStorage.setItem(LOCALE_STORAGE_KEY, next);
      } catch {
        // ignore storage errors
      }
      syncDocument(next);
      window.dispatchEvent(new Event(LOCALE_EVENT));
    },
    [syncDocument],
  );

  return { locale, setLocale, dict: DICT[locale] };
}
