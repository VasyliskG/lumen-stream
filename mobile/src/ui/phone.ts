import { useEffect, useState } from 'react';
import { AccessibilityInfo, AppState } from 'react-native';

/** False while the application is in the background. */
export function useIsActive(): boolean {
  const [isActive, setActive] = useState(AppState.currentState !== 'background');
  useEffect(() => {
    const { remove } = AppState.addEventListener('change', (state) =>
      setActive(state !== 'background'),
    );
    return remove;
  }, []);
  return isActive;
}

/** TalkBack or another application that reads the screen aloud. */
export function useScreenReader(): boolean {
  const [isOn, setOn] = useState(false);
  useEffect(() => {
    void AccessibilityInfo.isScreenReaderEnabled().then(setOn);
    const { remove } = AccessibilityInfo.addEventListener('screenReaderChanged', setOn);
    return remove;
  }, []);
  return isOn;
}
