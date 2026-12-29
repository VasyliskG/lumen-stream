import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';

/**
 * The key of a link from a letter. It stands after "#", which browsers send neither to
 * a server nor in Referer. It also leaves the address at once, so it does not stay in
 * the history of the browser.
 */
export function useLinkKey(): string {
  const { hash, pathname } = useLocation();
  const navigate = useNavigate();
  const [key, setKey] = useState('');
  if (hash.length > 1 && hash.slice(1) !== key) setKey(hash.slice(1));
  useEffect(() => {
    if (hash) void navigate(pathname, { replace: true });
  }, [hash, pathname, navigate]);
  return key;
}
