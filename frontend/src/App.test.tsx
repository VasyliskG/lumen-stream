import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { App } from './App.tsx';

describe('App', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('shows the API version when the API responds', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ name: 'lumen-stream', version: '1.2.3', commit: 'abc123' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      ),
    );

    render(<App />);

    expect(screen.getByRole('heading', { name: 'lumen-stream' })).toBeInTheDocument();
    expect(await screen.findByText('API 1.2.3 (abc123)')).toBeInTheDocument();
  });

  it('reports when the API is unavailable', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 503 })));

    render(<App />);

    expect(await screen.findByText('API is unavailable')).toBeInTheDocument();
  });
});
