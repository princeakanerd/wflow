import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MotionConfig } from 'motion/react';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router';
import { PrefsProvider } from './app/prefs';
import { I18nProvider } from './i18n';
import { ApiError } from './lib/api';
import { router } from './router';
import './styles/index.css';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 2_000,
      // Keep the previous render while refetching: no flash, no jump.
      placeholderData: (previous: unknown) => previous,
      retry: (count, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 2,
      refetchOnWindowFocus: true,
    },
  },
});

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <PrefsProvider>
        <I18nProvider>
          {/* Honour the reader's reduced-motion setting everywhere. */}
          <MotionConfig reducedMotion="user">
            <RouterProvider router={router} />
          </MotionConfig>
        </I18nProvider>
      </PrefsProvider>
    </QueryClientProvider>
  </StrictMode>,
);

// Installable and offline-capable (PWA). Registered after load so it never
// competes with first paint; skipped in development.
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      /* the app works without it */
    });
  });
}
