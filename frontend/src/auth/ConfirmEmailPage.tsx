import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router';
import { api, ApiError, unwrap } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { useLinkKey } from './linkKey.ts';
import { Stage } from './Stage.tsx';

/** The page of the link from a letter. The user presses a button, because mail
 * services open links on their own to check them. */
export function ConfirmEmailPage() {
  const t = useMessages();
  const key = useLinkKey();
  const queryClient = useQueryClient();
  const confirm = useMutation({
    mutationFn: () => unwrap(api.POST('/auth/email-confirmation', { body: { key } })),
    onSuccess: () => queryClient.invalidateQueries(meQuery),
  });
  const isGone = !key || (confirm.error instanceof ApiError && confirm.error.status === 404);

  if (confirm.isSuccess) {
    return (
      <Stage key="done" title={t.account.confirmedTitle}>
        <p className="lead">{t.account.confirmedLead}</p>
        <div className="actions">
          <Link to="/" className="button">
            {t.common.goHome}
          </Link>
        </div>
      </Stage>
    );
  }
  if (isGone) {
    return (
      <Stage key="gone" title={t.account.linkGoneTitle}>
        <p className="lead">{t.account.confirmLinkGone}</p>
        <div className="actions">
          <Link to="/settings" className="button">
            {t.account.openSettings}
          </Link>
        </div>
      </Stage>
    );
  }
  return (
    <Stage title={t.account.confirmTitle}>
      <p className="lead">{t.account.confirmLead}</p>
      <div role="alert">
        {confirm.error && <p className="form-error">{errorMessage(confirm.error)(t)}</p>}
      </div>
      <div className="actions">
        <button
          type="button"
          className="button"
          disabled={confirm.isPending}
          onClick={() => confirm.mutate()}
        >
          {t.account.confirm}
        </button>
      </div>
    </Stage>
  );
}
