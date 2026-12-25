import type { SubmitEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useMessages } from '../i18n/context.ts';
import { catalogUrl } from './filter.ts';

const maxLength = 200;

export function SearchForm() {
  const t = useMessages();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const current = params.get('q') ?? '';

  async function search(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const q = new FormData(event.currentTarget).get('q');
    await navigate(catalogUrl({ q: typeof q === 'string' ? q.trim() : '' }));
  }

  return (
    // The key puts the text of the address into the input after a navigation.
    <form key={current} role="search" className="search" onSubmit={(event) => void search(event)}>
      <input
        type="search"
        name="q"
        aria-label={t.catalog.searchLabel}
        placeholder={t.catalog.searchLabel}
        defaultValue={current}
        maxLength={maxLength}
      />
      <button type="submit" aria-label={t.catalog.searchButton}>
        <span className="header-label">{t.catalog.searchButton}</span>
        <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
          <path d="M16 16l4.5 4.5M17.5 11a6.5 6.5 0 1 1-13 0 6.5 6.5 0 0 1 13 0" />
        </svg>
      </button>
    </form>
  );
}
