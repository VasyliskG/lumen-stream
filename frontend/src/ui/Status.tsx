import type { ReactNode } from 'react';
import type { VideoStatus } from '../api/client.ts';

/** A lamp and a label: the lamp is lit when everyone sees the content. */
export function Status({ status, children }: { status: VideoStatus; children: ReactNode }) {
  return <p className={`status status-${status}`}>{children}</p>;
}
