import type { Text } from '../i18n/messages.ts';

export type Address = { server: string } | { error: Text };

/** Reads what the user typed as the address of the site: "lumen.example.com" is enough. */
export function parseAddress(input: string, allowHttp: boolean): Address {
  const text = input.trim();
  // A computer in a home network has no certificate.
  const scheme = allowHttp ? 'http' : 'https';
  let url: URL;
  try {
    url = new URL(/^[a-z]+:\/\//i.test(text) ? text : `${scheme}://${text}`);
  } catch {
    return { error: (t) => t.mobile.serverWrong };
  }
  if (!text || !url.hostname || /\s/.test(text) || url.username || url.password) {
    return { error: (t) => t.mobile.serverWrong };
  }
  if (url.protocol === 'https:' || (allowHttp && url.protocol === 'http:')) {
    return { server: `${url.protocol}//${url.host}` };
  }
  return {
    error: (t) => (url.protocol === 'http:' ? t.mobile.serverInsecure : t.mobile.serverWrong),
  };
}
