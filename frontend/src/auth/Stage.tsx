import type { ReactNode } from 'react';
import { pageTitle } from '../ui/title.ts';

type Props = { title: string; isWide?: boolean; children: ReactNode };

/** The lit screen of the pages on the way into the site. */
export function Stage({ title, isWide = false, children }: Props) {
  return (
    <main className="stage">
      <title>{pageTitle(title)}</title>
      <div className={`beam${isWide ? ' beam-wide' : ''}`}>
        <div className="sheet">
          <h1>{title}</h1>
          {children}
        </div>
      </div>
    </main>
  );
}
