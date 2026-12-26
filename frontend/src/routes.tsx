import type { QueryClient } from '@tanstack/react-query';
import { redirect, type RouteObject } from 'react-router';
import {
  requireAdmin,
  requireChannel,
  requireGuest,
  requireModerator,
  requireUser,
} from './auth/guards.ts';
import { LoginPage } from './auth/LoginPage.tsx';
import { RegisterPage } from './auth/RegisterPage.tsx';
import { WelcomePage } from './auth/WelcomePage.tsx';
import { CatalogPage } from './catalog/CatalogPage.tsx';
import { ChannelVideosPage } from './catalog/ChannelVideosPage.tsx';
import { movedCatalogUrl } from './catalog/filter.ts';
import { FeedPage } from './feed/FeedPage.tsx';
import { HistoryPage } from './history/HistoryPage.tsx';
import { NotificationsPage } from './notifications/NotificationsPage.tsx';
import { ErrorPage, NotFoundPage } from './pages/ErrorPage.tsx';
import { PlaylistPage } from './playlists/PlaylistPage.tsx';
import { PlaylistsPage } from './playlists/PlaylistsPage.tsx';
import { SubscriptionsPage } from './social/SubscriptionsPage.tsx';
import { Layout } from './ui/Layout.tsx';
import { WatchPage } from './watch/WatchPage.tsx';

// Most viewers never open the studio and the panels of moderators and administrators,
// so these pages load on demand.
export function createRoutes(queryClient: QueryClient): RouteObject[] {
  return [
    {
      element: <Layout />,
      hydrateFallbackElement: <></>,
      children: [
        {
          errorElement: <ErrorPage />,
          children: [
            {
              index: true,
              loader: ({ request }) => {
                const moved = movedCatalogUrl(request);
                return moved ? redirect(moved) : null;
              },
              element: <FeedPage />,
            },
            { path: 'videos', element: <CatalogPage /> },
            { path: 'login', loader: requireGuest(queryClient), element: <LoginPage /> },
            { path: 'register', loader: requireGuest(queryClient), element: <RegisterPage /> },
            { path: 'welcome', loader: requireUser(queryClient), element: <WelcomePage /> },
            { path: 'channels/:channelId', element: <ChannelVideosPage /> },
            {
              path: 'subscriptions',
              loader: requireUser(queryClient),
              element: <SubscriptionsPage />,
            },
            { path: 'history', loader: requireUser(queryClient), element: <HistoryPage /> },
            {
              path: 'notifications',
              loader: requireUser(queryClient),
              element: <NotificationsPage />,
            },
            { path: 'playlists', loader: requireUser(queryClient), element: <PlaylistsPage /> },
            { path: 'playlists/:playlistId', element: <PlaylistPage /> },
            { path: 'videos/:videoId', element: <WatchPage /> },
            {
              path: 'studio',
              loader: requireChannel(queryClient),
              lazy: { Component: async () => (await import('./studio/StudioPage.tsx')).StudioPage },
            },
            {
              path: 'studio/new',
              loader: requireChannel(queryClient),
              lazy: {
                Component: async () => (await import('./studio/NewVideoPage.tsx')).NewVideoPage,
              },
            },
            {
              path: 'studio/videos/:videoId',
              loader: requireChannel(queryClient),
              lazy: {
                Component: async () => (await import('./studio/EditVideoPage.tsx')).EditVideoPage,
              },
            },
            {
              path: 'studio/videos/:videoId/stats',
              loader: requireChannel(queryClient),
              lazy: {
                Component: async () => (await import('./studio/VideoStatsPage.tsx')).VideoStatsPage,
              },
            },
            {
              path: 'studio/stats',
              loader: requireChannel(queryClient),
              lazy: { Component: async () => (await import('./studio/StatsPage.tsx')).StatsPage },
            },
            {
              path: 'studio/channel',
              loader: requireUser(queryClient),
              lazy: {
                Component: async () => (await import('./studio/ChannelPage.tsx')).ChannelPage,
              },
            },
            {
              path: 'moderation',
              loader: requireModerator(queryClient),
              lazy: {
                Component: async () =>
                  (await import('./moderation/ModerationPage.tsx')).ModerationPage,
              },
            },
            {
              path: 'moderation/rules',
              loader: requireModerator(queryClient),
              lazy: {
                Component: async () => (await import('./moderation/RulesPage.tsx')).RulesPage,
              },
            },
            {
              path: 'admin',
              loader: requireAdmin(queryClient),
              lazy: {
                Component: async () => (await import('./admin/AdminLayout.tsx')).AdminLayout,
              },
              children: [
                { index: true, loader: () => redirect('/admin/users') },
                {
                  path: 'users',
                  lazy: {
                    Component: async () => (await import('./admin/UsersPage.tsx')).UsersPage,
                  },
                },
                {
                  path: 'categories',
                  lazy: {
                    Component: async () =>
                      (await import('./admin/CategoriesPage.tsx')).CategoriesPage,
                  },
                },
                {
                  path: 'clients',
                  lazy: {
                    Component: async () => (await import('./admin/ClientsPage.tsx')).ClientsPage,
                  },
                },
                {
                  path: 'clients/:clientId',
                  lazy: {
                    Component: async () => (await import('./admin/ClientPage.tsx')).ClientPage,
                  },
                },
                {
                  path: 'audit',
                  lazy: {
                    Component: async () => (await import('./admin/AuditPage.tsx')).AuditPage,
                  },
                },
              ],
            },
            { path: '*', element: <NotFoundPage /> },
          ],
        },
      ],
    },
  ];
}
