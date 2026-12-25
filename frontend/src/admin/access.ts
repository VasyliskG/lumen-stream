import { useQueryClient } from '@tanstack/react-query';
import { useCallback, useEffect } from 'react';
import { ApiError } from '../api/client.ts';
import { meQuery, reload } from '../api/queries.ts';
import { useSignInRedirect } from '../social/signIn.ts';

/**
 * Handles the loss of access after a click. Another administrator may take the role
 * away while the panel is open; after 403 the roles are read again, and the panel
 * closes. Returns true when there is nothing more to show.
 */
export function useAccessErrors() {
  const { recover401 } = useSignInRedirect();
  const checkRoles = useCheckRoles();
  return (error: unknown): boolean => {
    checkRoles(error);
    return recover401(error);
  };
}

/** The same for a list that did not load. */
export function useAccessCheck(error: unknown) {
  const checkRoles = useCheckRoles();
  useEffect(() => checkRoles(error), [checkRoles, error]);
}

function useCheckRoles() {
  const queryClient = useQueryClient();
  return useCallback(
    (error: unknown) => {
      if (error instanceof ApiError && error.status === 403) {
        void reload(queryClient, meQuery.queryKey);
      }
    },
    [queryClient],
  );
}
