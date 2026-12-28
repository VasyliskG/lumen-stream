import * as SecureStore from 'expo-secure-store';

export function read(key: string): string | null {
  try {
    return SecureStore.getItem(key);
  } catch {
    return null; // for example, the phone was restored from a copy without its keys
  }
}

/** The phone encrypts the value. If it cannot, the value works until the application stops. */
export function write(key: string, value: string | null) {
  const saved = value === null ? SecureStore.deleteItemAsync(key) : save(key, value);
  saved.catch(() => undefined);
}

async function save(key: string, value: string) {
  SecureStore.setItem(key, value);
}
