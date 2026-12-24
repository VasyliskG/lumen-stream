import type { QueryClient } from '@tanstack/react-query';
import type { RouteObject } from 'react-router';
import { requireChannel, requireGuest, requireUser } from './auth/guards.ts';
import { LoginPage } from './auth/LoginPage.tsx';
import { RegisterPage } from './auth/RegisterPage.tsx';
import { WelcomePage } from './auth/WelcomePage.tsx';
import { ErrorPage, NotFoundPage } from './pages/ErrorPage.tsx';
import { HomePage } from './pages/HomePage.tsx';
import { ChannelPage } from './studio/ChannelPage.tsx';
import { EditVideoPage } from './studio/EditVideoPage.tsx';
import { NewVideoPage } from './studio/NewVideoPage.tsx';
import { StudioPage } from './studio/StudioPage.tsx';
import { Layout } from './ui/Layout.tsx';
import { WatchPage } from './watch/WatchPage.tsx';

export function createRoutes(queryClient: QueryClient): RouteObject[] {
  return [
    {
      element: <Layout />,
      hydrateFallbackElement: <></>,
      children: [
        {
          errorElement: <ErrorPage />,
          children: [
            { index: true, element: <HomePage /> },
            { path: 'login', loader: requireGuest(queryClient), element: <LoginPage /> },
            { path: 'register', loader: requireGuest(queryClient), element: <RegisterPage /> },
            { path: 'welcome', loader: requireUser(queryClient), element: <WelcomePage /> },
            { path: 'videos/:videoId', element: <WatchPage /> },
            { path: 'studio', loader: requireChannel(queryClient), element: <StudioPage /> },
            { path: 'studio/new', loader: requireChannel(queryClient), element: <NewVideoPage /> },
            {
              path: 'studio/videos/:videoId',
              loader: requireChannel(queryClient),
              element: <EditVideoPage />,
            },
            { path: 'studio/channel', loader: requireUser(queryClient), element: <ChannelPage /> },
            { path: '*', element: <NotFoundPage /> },
          ],
        },
      ],
    },
  ];
}
