import { useSyncExternalStore } from 'react';

/** Only Chromium has it. */
type Connection = EventTarget & { saveData?: boolean; effectiveType?: string };
const connection = () => (navigator as Navigator & { connection?: Connection }).connection;

/** Bits a second. Less than this is not enough for two videos at a time. */
const slowBandwidth = 700_000;

let measured: number | undefined;
const listeners = new Set<() => void>();

/** What the last video has measured. The next one starts with it. */
export const lastBandwidth = () => measured;

export function reportBandwidth(bandwidth: number | undefined) {
  measured = bandwidth ?? measured;
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  const network = connection();
  listeners.add(listener);
  network?.addEventListener('change', listener);
  return () => {
    listeners.delete(listener);
    network?.removeEventListener('change', listener);
  };
}

function mustSave(): boolean {
  const { saveData = false, effectiveType = '' } = connection() ?? {};
  return (
    saveData ||
    ['slow-2g', '2g', '3g'].includes(effectiveType) ||
    (measured !== undefined && measured < slowBandwidth)
  );
}

/** Whether nothing should load in advance: the viewer saves traffic or the network is slow. */
export const useSavingMode = () => useSyncExternalStore(subscribe, mustSave);
