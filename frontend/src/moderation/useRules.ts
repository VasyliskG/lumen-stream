import { useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type Rule, type RuleInput } from '../api/client.ts';
import { rulesQuery } from '../api/queries.ts';
import { sameRule } from './rules.ts';

/** The rule is not the one that the moderator sees. */
export class RuleChanged extends Error {
  /** The rule as it is now, or nothing if it is deleted. */
  readonly current: Rule | undefined;

  constructor(current: Rule | undefined) {
    super('the rule has changed');
    this.name = 'RuleChanged';
    this.current = current;
  }
}

/** Changes of the rules. The answers go to the loaded list: every request for a
 * new one would spend the limit of the moderation service. */
export function useRules() {
  const queryClient = useQueryClient();

  async function apply(change: (rules: Rule[]) => Rule[]) {
    // A list that is still loading does not have the change yet.
    await queryClient.cancelQueries(rulesQuery);
    queryClient.setQueryData(rulesQuery.queryKey, (old) => old && change(old));
    if (!queryClient.getQueryData(rulesQuery.queryKey)) {
      await queryClient.invalidateQueries(rulesQuery);
    }
  }

  const drop = (id: string) => apply((rules) => rules.filter((rule) => rule.id !== id));

  return {
    async create(body: RuleInput) {
      const created = await unwrap(api.POST('/moderation/rules', { body }));
      await apply((rules) => [...rules, created]);
    },

    /** Throws RuleChanged instead of replacing what somebody else has saved. */
    async update(seen: Rule, body: RuleInput) {
      const rules = await queryClient.fetchQuery({ ...rulesQuery, staleTime: 0 });
      const current = rules.find(({ id }) => id === seen.id);
      if (!current || !sameRule(current, seen)) throw new RuleChanged(current);
      try {
        const updated = await unwrap(
          api.PUT('/moderation/rules/{ruleId}', { params: { path: { ruleId: seen.id } }, body }),
        );
        await apply((old) => old.map((rule) => (rule.id === seen.id ? updated : rule)));
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 404)) throw error;
        await drop(seen.id);
        throw new RuleChanged(undefined);
      }
    },

    async remove(id: string) {
      try {
        const params = { path: { ruleId: id } };
        await unwrap(api.DELETE('/moderation/rules/{ruleId}', { params }));
      } catch (error) {
        // Already deleted in another tab.
        if (!(error instanceof ApiError && error.status === 404)) throw error;
      }
      await drop(id);
    },
  };
}
