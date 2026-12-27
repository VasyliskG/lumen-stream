import { useEffect, useState, type ReactNode } from 'react';
import { isRouteErrorResponse, Link, useRouteError } from 'react-router';
import { ApiError } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon, type IconName } from '../ui/Icon.tsx';
import { pageTitle } from '../ui/title.ts';
import { mayReload, PageNotLoaded, reloadOnce } from './lazyPage.ts';

export function NotFoundPage() {
  const t = useMessages();
  return (
    <Message
      icon="search"
      name={t.common.notFoundTitle}
      heading={t.common.notFoundHeading}
      text={t.common.notFoundText}
      actions={
        <>
          <Link to="/" className="button">
            {t.common.goHome}
          </Link>
          <Link to="/videos" className="button button-quiet">
            {t.common.goToCatalog}
          </Link>
        </>
      }
    />
  );
}

/** Shown when a page cannot be loaded. */
export function ErrorPage() {
  const t = useMessages();
  const error = useRouteError();
  const isOldTab = error instanceof PageNotLoaded;
  const [isReloading, setReloading] = useState(() => isOldTab && mayReload());

  useEffect(() => {
    if (!isReloading) return;
    void reloadOnce().then((isDone) => {
      if (!isDone) setReloading(false);
    });
  }, [isReloading]);

  const isMissing =
    (isRouteErrorResponse(error) || error instanceof ApiError) && error.status === 404;
  if (isMissing) return <NotFoundPage />;
  if (isReloading) return <main className="page" aria-busy="true" />;
  return (
    <Message
      icon="warning"
      name={t.common.errorTitle}
      heading={t.common.errorHeading}
      text={errorMessage(error)(t)}
      actions={
        <button type="button" className="button" onClick={() => window.location.reload()}>
          {t.common.reload}
        </button>
      }
    />
  );
}

type MessageProps = {
  icon: IconName;
  /** For the tab of the browser. */
  name: string;
  heading: string;
  text: string;
  actions: ReactNode;
};

function Message({ icon, name, heading, text, actions }: MessageProps) {
  return (
    <main className="page">
      <title>{pageTitle(name)}</title>
      <div className="empty">
        <span className="empty-icon">
          <Icon name={icon} />
        </span>
        <h1>{heading}</h1>
        <p className="lead">{text}</p>
        <div className="empty-actions">{actions}</div>
      </div>
    </main>
  );
}
