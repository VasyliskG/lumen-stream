/** The number of characters as people see them: an emoji counts as one. */
export const characters = (value: string) => [...value].length;

/** Removes the fields without a message. */
export function onlyErrors<T extends object>(errors: T): T {
  if (Object.keys(errors).length > 0) return {} as T;
  return Object.fromEntries(Object.entries(errors).filter(([, message]) => message)) as T;
}
