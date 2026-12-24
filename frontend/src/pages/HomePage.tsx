import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { meQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';

export function HomePage() {
  const { data: user, error, isPending } = useQuery(meQuery);

  return (
    <main className="page">
      <title>lumen-stream</title>
      <h1>Тут поки немає відео</h1>
      {isPending && <p role="status">Завантажуємо…</p>}
      {error && <p className="form-error">{errorMessage(error)}</p>}
      {user && (
        <p className="lead">
          Каталог з’явиться згодом. А поки <Link to="/welcome">виберіть теми</Link> для своєї
          стрічки або <Link to="/studio">додайте власне відео</Link>.
        </p>
      )}
      {user === null && (
        <p className="lead">
          Каталог з’явиться згодом. <Link to="/register">Створіть акаунт</Link>, щоб вибрати теми
          для своєї стрічки.
        </p>
      )}
    </main>
  );
}
