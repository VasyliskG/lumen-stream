import type { QueryClient } from '@tanstack/react-query';
import { redirect, type RouteObject } from 'react-router';
import {
  requireAdmin,
  requireChannel,
  requireGuest,
  requireModerator,
  requireUser,
} from './auth/guards.ts';
import { ConfirmEmailPage } from './auth/ConfirmEmailPage.tsx';
import { ForgotPasswordPage } from './auth/ForgotPasswordPage.tsx';
import { LoginPage } from './auth/LoginPage.tsx';
import { RegisterPage } from './auth/RegisterPage.tsx';
import { ResetPasswordPage } from './auth/ResetPasswordPage.tsx';
import { SettingsPage } from './auth/SettingsPage.tsx';
import { WelcomePage } from './auth/WelcomePage.tsx';
import { CatalogPage } from './catalog/CatalogPage.tsx';
import { ChannelVideosPage } from './catalog/ChannelVideosPage.tsx';
import { movedCatalogUrl } from './catalog/filter.ts';
import { CommunityPage } from './community/CommunityPage.tsx';
import { PostPage } from './community/PostPage.tsx';
import { FeedPage } from './feed/FeedPage.tsx';
import { InterestsPage } from './feed/InterestsPage.tsx';
import { HistoryPage } from './history/HistoryPage.tsx';
import { NotificationsPage } from './notifications/NotificationsPage.tsx';
import { ErrorPage, NotFoundPage } from './pages/ErrorPage.tsx';
import { lazyPage } from './pages/lazyPage.ts';
import { PlaylistPage } from './playlists/PlaylistPage.tsx';
import { PlaylistsPage } from './playlists/PlaylistsPage.tsx';
import { ShortsPage } from './shorts/ShortsPage.tsx';
import { SubscriptionsPage } from './social/SubscriptionsPage.tsx';
import { openDraft } from './studio/openDraft.ts';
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
            {
              path: 'forgot-password',
              loader: requireGuest(queryClient),
              element: <ForgotPasswordPage />,
            },
            { path: 'reset-password', element: <ResetPasswordPage /> },
            { path: 'confirm-email', element: <ConfirmEmailPage /> },
            { path: 'settings', loader: requireUser(queryClient), element: <SettingsPage /> },
            { path: 'interests', loader: requireUser(queryClient), element: <InterestsPage /> },
            // One route, so the feed stays when it changes the address.
            { path: 'shorts/:videoId?', element: <ShortsPage /> },
            { path: 'channels/:channelId', element: <ChannelVideosPage format="regular" /> },
            { path: 'channels/:channelId/shorts', element: <ChannelVideosPage format="short" /> },
            {
              path: 'channels/:channelId/community',
              element: <ChannelVideosPage format="community" />,
            },
            { path: 'posts/:postId', element: <PostPage /> },
            { path: 'community', loader: requireUser(queryClient), element: <CommunityPage /> },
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
              lazy: lazyPage(() => import('./studio/StudioPage.tsx'), 'StudioPage'),
            },
            {
              path: 'studio/new',
              loader: openDraft(queryClient),
              lazy: lazyPage(() => import('./studio/NewVideoPage.tsx'), 'NewVideoPage'),
            },
            {
              path: 'studio/videos/:videoId',
              loader: requireChannel(queryClient),
              lazy: lazyPage(() => import('./studio/EditVideoPage.tsx'), 'EditVideoPage'),
            },
            {
              path: 'studio/videos/:videoId/stats',
              loader: requireChannel(queryClient),
              lazy: lazyPage(() => import('./studio/VideoStatsPage.tsx'), 'VideoStatsPage'),
            },
            {
              path: 'studio/videos/:videoId/subtitles',
              loader: requireChannel(queryClient),
              lazy: lazyPage(() => import('./studio/SubtitlesPage.tsx'), 'SubtitlesPage'),
            },
            {
              path: 'studio/stats',
              loader: requireChannel(queryClient),
              lazy: lazyPage(() => import('./studio/StatsPage.tsx'), 'StatsPage'),
            },
            {
              path: 'studio/channel',
              loader: requireUser(queryClient),
              lazy: lazyPage(() => import('./studio/ChannelPage.tsx'), 'ChannelPage'),
            },
            {
              path: 'moderation',
              loader: requireModerator(queryClient),
              lazy: lazyPage(() => import('./moderation/ModerationPage.tsx'), 'ModerationPage'),
            },
            {
              path: 'moderation/rules',
              loader: requireModerator(queryClient),
              lazy: lazyPage(() => import('./moderation/RulesPage.tsx'), 'RulesPage'),
            },
            {
              path: 'admin',
              loader: requireAdmin(queryClient),
              lazy: lazyPage(() => import('./admin/AdminLayout.tsx'), 'AdminLayout'),
              children: [
                { index: true, loader: () => redirect('/admin/users') },
                {
                  path: 'users',
                  lazy: lazyPage(() => import('./admin/UsersPage.tsx'), 'UsersPage'),
                },
                {
                  path: 'categories',
                  lazy: lazyPage(() => import('./admin/CategoriesPage.tsx'), 'CategoriesPage'),
                },
                {
                  path: 'clients',
                  lazy: lazyPage(() => import('./admin/ClientsPage.tsx'), 'ClientsPage'),
                },
                {
                  path: 'clients/:clientId',
                  lazy: lazyPage(() => import('./admin/ClientPage.tsx'), 'ClientPage'),
                },
                {
                  path: 'audit',
                  lazy: lazyPage(() => import('./admin/AuditPage.tsx'), 'AuditPage'),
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
