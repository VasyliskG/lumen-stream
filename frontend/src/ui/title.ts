export const siteName = 'lumen-stream';

/** What the tab of the browser shows. */
export const pageTitle = (name: string) => `${name} — ${siteName}`;

/** The heading of the page, see PageHead. */
export const titleId = 'page-title';

/** For the focus of a button that has disappeared together with its row. */
export const focusTitle = () => document.getElementById(titleId)?.focus({ preventScroll: true });
