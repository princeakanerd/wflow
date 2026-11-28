import { createBrowserRouter } from 'react-router';
import { RouteError } from './components/RouteError';
import { SiteLayout } from './site/SiteLayout';
import { Home } from './site/Home';

// The product site loads first; the ward app (and its chart) is split out and
// fetched only when someone steps into the ward.
export const router = createBrowserRouter([
  {
    element: <SiteLayout />,
    errorElement: <RouteError />,
    children: [{ index: true, element: <Home /> }],
  },
  {
    path: '/app',
    errorElement: <RouteError />,
    lazy: async () => ({ Component: (await import('./app/AppLayout')).AppLayout }),
    children: [
      { index: true, lazy: async () => ({ Component: (await import('./app/WardPage')).WardPage }) },
      { path: 'bed/:bed', lazy: async () => ({ Component: (await import('./app/WardPage')).WardPage }) },
      { path: 'follow-up', lazy: async () => ({ Component: (await import('./app/FollowUpPage')).FollowUpPage }) },
      { path: 'handover', lazy: async () => ({ Component: (await import('./app/HandoverPage')).HandoverPage }) },
      { path: 'system', lazy: async () => ({ Component: (await import('./app/SystemPage')).SystemPage }) },
    ],
  },
  { path: '*', element: <RouteError notFound /> },
]);
