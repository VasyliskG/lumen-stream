import type { ReactNode } from 'react';
import type { messages } from './uk/index.ts';

/** All texts of the interface. Ukrainian is the main language, the others repeat its keys. */
export type Messages = typeof messages;

/**
 * A text that is chosen now and shown later. It is kept as a function, so after a
 * change of the language an error or a notice on the screen is translated too.
 */
export type Text<Result = string> = (t: Messages) => Result;

/** Puts a link or another element around a part of a sentence. */
export type Wrap = (text: string) => ReactNode;

/** The label of a value that comes from the server and may be unknown here. */
export function labelOf(labels: Record<string, string>, value: string): string | undefined {
  return Object.hasOwn(labels, value) ? labels[value] : undefined;
}
