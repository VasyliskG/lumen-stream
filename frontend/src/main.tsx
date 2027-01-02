import '@fontsource-variable/geologica/wght.css';
import './styles.css';
import { QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { createBrowserRouter } from 'react-router';
import { RouterProvider } from 'react-router/dom';
import { newQueryClient } from './api/queries.ts';
import { LanguageProvider } from './i18n/LanguageProvider.tsx';
import { loadLanguage, preferredLanguage } from './i18n/languages.ts';
import { createRoutes } from './routes.tsx';

const root = document.getElementById('root');
if (!root) {
  throw new Error('Root element #root not found');
}

const queryClient = newQueryClient();
// The router starts to load the data of the page while the texts are on the way.
const router = createBrowserRouter(createRoutes(queryClient));
const language = await loadLanguage(preferredLanguage());

createRoot(root).render(
  <StrictMode>
    <LanguageProvider initial={language}>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </LanguageProvider>
  </StrictMode>,
);

// measure
