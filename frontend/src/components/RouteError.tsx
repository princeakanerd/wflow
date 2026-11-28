import { Link, isRouteErrorResponse, useRouteError } from 'react-router';
import { Logo } from './Logo';

export function RouteError({ notFound }: { notFound?: boolean }) {
  const error = useRouteError();
  const missing = notFound || (isRouteErrorResponse(error) && error.status === 404);
  return (
    <main className="grid min-h-dvh place-items-center bg-plum-950 px-6 text-paper-100">
      <div className="max-w-md text-center">
        <Logo tone="light" className="mb-10" />
        <p className="eyebrow text-marigold-400">{missing ? 'Not found' : 'Something went wrong'}</p>
        <h1 className="mt-3 font-display text-5xl">{missing ? 'This page is not on the chart.' : 'The page stopped unexpectedly.'}</h1>
        <p className="mt-4 text-paper-300">
          {missing ? 'The address may be mistyped.' : 'Your recorded entries are safe on the ward server. Reload to continue.'}
        </p>
        <div className="mt-8 flex justify-center gap-3">
          <Link to="/" className="rounded-full border border-paper-100/30 px-5 py-3 hover:bg-white/5">Home</Link>
          <Link to="/app" className="rounded-full bg-marigold-500 px-5 py-3 font-medium text-plum-950 hover:bg-marigold-400">Open the ward</Link>
        </div>
      </div>
    </main>
  );
}
