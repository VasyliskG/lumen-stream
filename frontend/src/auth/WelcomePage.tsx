import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { api, ApiError, unwrap } from '../api/client.ts';
import { categoriesQuery, meQuery } from '../api/queries.ts';
import { TopicChoice } from '../feed/TopicChoice.tsx';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { nextPath } from './guards.ts';
import { Stage } from './Stage.tsx';

/** The first step after registration: topics for the first recommendations. */
export function WelcomePage() {
  const t = useMessages();
  const categories = useQuery(categoriesQuery);
  const { data: user } = useQuery(meQuery);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { pathname, search } = useLocation();
  const requested = nextPath(search);
  const next = requested === pathname ? '/' : requested;
  const [chosen, setChosen] = useState<ReadonlySet<number>>(new Set());

  const save = useMutation({
    mutationFn: (categoryIds: number[]) =>
      unwrap(api.PUT('/me/categories', { body: { categoryIds } })),
    onSuccess: () => navigate(next, { replace: true }),
    onError: async (error) => {
      if (error instanceof ApiError && error.status === 401) {
        queryClient.setQueryData(meQuery.queryKey, null);
        await navigate(`/login?${new URLSearchParams({ next: pathname })}`);
      }
    },
  });

  const error = categories.error ?? save.error;

  return (
    <Stage title={t.auth.topicsTitle} isWide>
      {user?.mustConfirmEmail && <p className="lead">{t.account.confirmLetter(user.email)}</p>}
      <p className="lead">{t.auth.topicsLead}</p>
      {categories.data && (
        <TopicChoice categories={categories.data} chosen={chosen} onChange={setChosen} />
      )}
      {categories.isPending && <p role="status">{t.auth.loadingTopics}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      <div className="actions">
        <button
          type="button"
          className="button"
          disabled={chosen.size === 0 || save.isPending}
          onClick={() => save.mutate([...chosen])}
        >
          {t.auth.saveTopics}
        </button>
        <Link to={next}>{t.auth.skip}</Link>
      </div>
    </Stage>
  );
}
