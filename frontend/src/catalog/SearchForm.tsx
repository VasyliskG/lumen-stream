import type { SubmitEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { catalogUrl } from './filter.ts';

const maxLength = 200;

export function SearchForm() {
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
        aria-label="Пошук відео"
        placeholder="Пошук відео"
        defaultValue={current}
        maxLength={maxLength}
      />
      <button type="submit">Знайти</button>
    </form>
  );
}
