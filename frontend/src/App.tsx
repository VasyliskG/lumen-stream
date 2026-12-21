import { useEffect, useState } from 'react';

type VersionInfo = {
  name: string;
  version: string;
  commit: string;
};

type ApiState = { status: 'loading' } | { status: 'ok'; info: VersionInfo } | { status: 'error' };

export function App() {
  const [api, setApi] = useState<ApiState>({ status: 'loading' });

  useEffect(() => {
    const controller = new AbortController();

    fetch('/api/v1/version', { signal: controller.signal })
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.json() as Promise<VersionInfo>;
      })
      .then((info) => setApi({ status: 'ok', info }))
      .catch((err: unknown) => {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        setApi({ status: 'error' });
      });

    return () => controller.abort();
  }, []);

  return (
    <main>
      <h1>lumen-stream</h1>
      <p role="status">
        {api.status === 'loading' && 'Connecting to the API…'}
        {api.status === 'ok' && `API ${api.info.version} (${api.info.commit})`}
        {api.status === 'error' && 'API is unavailable'}
      </p>
    </main>
  );
}
