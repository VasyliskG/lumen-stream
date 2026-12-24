import { isRouteErrorResponse, Link, useRouteError } from 'react-router';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { pageTitle } from '../ui/title.ts';

export function NotFoundPage() {
  const t = useMessages();
  return (
    <main className="page">
      <title>{pageTitle(t.common.notFoundTitle)}</title>
      <h1>{t.common.notFoundHeading}</h1>
      <p className="lead">
        {t.common.notFoundText((text) => (
          <Link to="/">{text}</Link>
        ))}
      </p>
    </main>
  );
}

/** Shown when a page cannot be loaded. */
export function ErrorPage() {
  const t = useMessages();
  const error = useRouteError();
  if (isRouteErrorResponse(error) && error.status === 404) return <NotFoundPage />;
  return (
    <main className="page">
      <title>{pageTitle(t.common.errorTitle)}</title>
      <h1>{t.common.errorHeading}</h1>
      <p className="lead">{errorMessage(error)(t)}</p>
      <button type="button" className="button" onClick={() => window.location.reload()}>
        {t.common.reload}
      </button>
    </main>
  );
}
