import type { QueryClient } from '@tanstack/react-query';
import type { RouteObject } from 'react-router';
import { requireGuest, requireUser } from './auth/guards.ts';
import { LoginPage } from './auth/LoginPage.tsx';
import { RegisterPage } from './auth/RegisterPage.tsx';
import { WelcomePage } from './auth/WelcomePage.tsx';
import { ErrorPage, NotFoundPage } from './pages/ErrorPage.tsx';
import { HomePage } from './pages/HomePage.tsx';
import { Layout } from './ui/Layout.tsx';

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
            { path: '*', element: <NotFoundPage /> },
          ],
        },
      ],
    },
  ];
}
