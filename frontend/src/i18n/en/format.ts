import { createCount, createFormat } from '../format.ts';

export const format = createFormat('en');
export const count = createCount<'one' | 'other'>('en', 'other');
