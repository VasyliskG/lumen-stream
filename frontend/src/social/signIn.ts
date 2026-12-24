import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useLocation, useNavigate } from 'react-router';
import { ApiError } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';

/** Sends guests and expired sessions to the sign-in page with a return address. */
export function useSignInRedirect() {
  const { data: user } = useQuery(meQuery);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { pathname, search } = useLocation();

  function goToSignIn() {
    void navigate(`/login?${new URLSearchParams({ next: pathname + search })}`);
  }

  function recover401(error: unknown): boolean {
    if (error instanceof ApiError && error.status === 401) {
      queryClient.setQueryData(meQuery.queryKey, null);
      goToSignIn();
      return true;
    }
    return false;
  }

  return { user, goToSignIn, recover401 };
}
