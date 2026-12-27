jest.mock('expo-secure-store', () => {
  const values = new Map<string, string>();
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    deleteItemAsync: async (key: string) => void values.delete(key),
  };
});

jest.mock('expo-crypto', () => ({ randomUUID: () => crypto.randomUUID() }));

jest.mock('expo-video', () => jest.requireActual('./player.tsx'));
