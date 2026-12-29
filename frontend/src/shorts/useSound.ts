import { useState } from 'react';

/** The choice is for all short videos until the site is closed. */
let wantsSound = true;

/**
 * A browser may refuse to start with sound before the viewer has done something on the
 * page. Then the videos play without it until the button is pressed.
 */
export function useSound() {
  const [isWanted, setWanted] = useState(wantsSound);
  const [isBlocked, setBlocked] = useState(false);
  const isMuted = !isWanted || isBlocked;

  function toggle() {
    wantsSound = isMuted;
    setWanted(isMuted);
    setBlocked(false);
  }

  return { isMuted, isBlocked: isWanted && isBlocked, toggle, block: () => setBlocked(true) };
}
