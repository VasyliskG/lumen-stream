import type { ReactNode } from 'react';
import { useMessages } from '../i18n/context.ts';

/** Shows beside a form how others will see what the author writes. */
export function Preview({ children }: { children: ReactNode }) {
  const t = useMessages();
  return (
    <aside className="preview" aria-labelledby="preview-title">
      <h2 id="preview-title">{t.studio.preview}</h2>
      <div className="preview-box">{children}</div>
    </aside>
  );
}
