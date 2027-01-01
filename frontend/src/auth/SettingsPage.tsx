import { useQuery } from '@tanstack/react-query';
import { meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { NewsSettings } from '../notifications/NewsSettings.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { ConfirmEmailNotice } from './ConfirmEmailNotice.tsx';
import { PasswordForm } from './PasswordForm.tsx';
import { Sessions } from './Sessions.tsx';

export function SettingsPage() {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  if (!user) return null;
  return (
    <main className="page settings">
      <title>{pageTitle(t.account.title)}</title>
      <PageHead title={t.account.title} />
      {user.mustConfirmEmail && (
        <section aria-labelledby="confirm-heading">
          <h2 id="confirm-heading">{t.account.confirmTitle}</h2>
          <ConfirmEmailNotice />
        </section>
      )}
      <section aria-labelledby="news-heading">
        <h2 id="news-heading">{t.notifications.title}</h2>
        <NewsSettings />
      </section>
      <section aria-labelledby="password-heading">
        <h2 id="password-heading">{t.account.changePassword}</h2>
        <PasswordForm email={user.email} />
      </section>
      <section aria-labelledby="sessions-heading">
        <h2 id="sessions-heading">{t.account.sessions}</h2>
        <Sessions />
      </section>
    </main>
  );
}
