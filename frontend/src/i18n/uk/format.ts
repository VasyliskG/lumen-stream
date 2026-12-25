import { createCount, createFormat } from '../format.ts';

export const format = createFormat('uk');
export const count = createCount<'one' | 'few' | 'many'>('uk', 'many');
