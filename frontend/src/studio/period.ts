import { useSearchParams } from 'react-router';
import type { StatsDays } from '../api/client.ts';

export const periods: StatsDays[] = [7, 28, 90];

/** The period stays in the address, so a link and the Back button keep it. */
export function usePeriod(): [StatsDays, (days: string) => void] {
  const [params, setParams] = useSearchParams();
  const days = periods.find((value) => String(value) === params.get('days')) ?? 28;
  return [days, (value) => setParams({ days: value }, { replace: true })];
}
