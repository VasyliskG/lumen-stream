import type { QueryClient } from '@tanstack/react-query';
import { redirect, type RouteObject } from 'react-router';
import { AdminLayout } from './admin/AdminLayout.tsx';
import { AuditPage } from './admin/AuditPage.tsx';
import { CategoriesPage } from './admin/CategoriesPage.tsx';
import { ClientPage } from './admin/ClientPage.tsx';
import { ClientsPage } from './admin/ClientsPage.tsx';
import { UsersPage } from './admin/UsersPage.tsx';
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
import { ModerationPage } from './moderation/ModerationPage.tsx';
import { RulesPage } from './moderation/RulesPage.tsx';
import { NotificationsPage } from './notifications/NotificationsPage.tsx';
import { ErrorPage, NotFoundPage } from './pages/ErrorPage.tsx';
import { PlaylistPage } from './playlists/PlaylistPage.tsx';
import { PlaylistsPage } from './playlists/PlaylistsPage.tsx';
import { SubscriptionsPage } from './social/SubscriptionsPage.tsx';
import { ChannelPage } from './studio/ChannelPage.tsx';
import { EditVideoPage } from './studio/EditVideoPage.tsx';
import { NewVideoPage } from './studio/NewVideoPage.tsx';
import { StatsPage } from './studio/StatsPage.tsx';
import { StudioPage } from './studio/StudioPage.tsx';
import { VideoStatsPage } from './studio/VideoStatsPage.tsx';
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
            { path: 'studio', loader: requireChannel(queryClient), element: <StudioPage /> },
            { path: 'studio/new', loader: requireChannel(queryClient), element: <NewVideoPage /> },
            {
              path: 'studio/videos/:videoId',
              loader: requireChannel(queryClient),
              element: <EditVideoPage />,
            },
            {
              path: 'studio/videos/:videoId/stats',
              loader: requireChannel(queryClient),
              element: <VideoStatsPage />,
            },
            { path: 'studio/stats', loader: requireChannel(queryClient), element: <StatsPage /> },
            { path: 'studio/channel', loader: requireUser(queryClient), element: <ChannelPage /> },
            {
              path: 'moderation',
              loader: requireModerator(queryClient),
              element: <ModerationPage />,
            },
            {
              path: 'moderation/rules',
              loader: requireModerator(queryClient),
              element: <RulesPage />,
            },
            {
              path: 'admin',
              loader: requireAdmin(queryClient),
              element: <AdminLayout />,
              children: [
                { index: true, loader: () => redirect('/admin/users') },
                { path: 'users', element: <UsersPage /> },
                { path: 'categories', element: <CategoriesPage /> },
                { path: 'clients', element: <ClientsPage /> },
                { path: 'clients/:clientId', element: <ClientPage /> },
                { path: 'audit', element: <AuditPage /> },
              ],
            },
            { path: '*', element: <NotFoundPage /> },
          ],
        },
      ],
    },
  ];
}
