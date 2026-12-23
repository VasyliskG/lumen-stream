import { isRouteErrorResponse, Link, useRouteError } from 'react-router';
import { errorMessage } from '../ui/errorMessage.ts';

export function NotFoundPage() {
  return (
    <main className="page">
      <title>Сторінку не знайдено — lumen-stream</title>
      <h1>Такої сторінки немає</h1>
      <p className="lead">
        Можливо, в адресі помилка. <Link to="/">Перейдіть на головну</Link>.
      </p>
    </main>
  );
}

/** Shown when a page cannot be loaded. */
export function ErrorPage() {
  const error = useRouteError();
  if (isRouteErrorResponse(error) && error.status === 404) return <NotFoundPage />;
  return (
    <main className="page">
      <title>Помилка — lumen-stream</title>
      <h1>Сторінка не відкрилася</h1>
      <p className="lead">{errorMessage(error)}</p>
      <button type="button" className="button" onClick={() => window.location.reload()}>
        Оновити сторінку
      </button>
    </main>
  );
}
