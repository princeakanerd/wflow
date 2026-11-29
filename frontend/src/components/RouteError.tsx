import { Link, isRouteErrorResponse, useRouteError } from 'react-router';
import { useI18n } from '../i18n';
import { Logo } from './Logo';

export function RouteError({ notFound }: { notFound?: boolean }) {
  const { t } = useI18n();
  const error = useRouteError();
  const missing = notFound || (isRouteErrorResponse(error) && error.status === 404);
  return (
    <main className="grid min-h-dvh place-items-center bg-plum-950 px-6 text-paper-100">
      <div className="max-w-md text-center">
        <Logo tone="light" className="mb-10" />
        <p className="eyebrow text-marigold-400">{missing ? t('error.notFoundEyebrow') : t('error.wrongEyebrow')}</p>
        <h1 className="mt-3 font-display text-5xl">{missing ? t('error.notFoundTitle') : t('error.wrongTitle')}</h1>
        <p className="mt-4 text-paper-300">
          {missing ? t('error.notFoundBody') : t('error.wrongBody')}
        </p>
        <div className="mt-8 flex justify-center gap-3">
          <Link to="/" className="rounded-full border border-paper-100/30 px-5 py-3 hover:bg-white/5">{t('error.home')}</Link>
          <Link to="/app" className="rounded-full bg-marigold-500 px-5 py-3 font-medium text-plum-950 hover:bg-marigold-400">{t('site.openWard')}</Link>
        </div>
      </div>
    </main>
  );
}
