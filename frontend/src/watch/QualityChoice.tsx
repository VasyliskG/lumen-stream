import { useMessages } from '../i18n/context.ts';
import { automatic, type PlaybackState } from './playback.ts';

type Props = {
  playback: PlaybackState;
  chosen: number;
  onChoose: (index: number) => void;
};

export function QualityChoice({ playback: { qualities, current }, chosen, onChoose }: Props) {
  const t = useMessages();
  if (qualities.length < 2) return null;
  const playing = qualities.find(({ index }) => index === current)?.label;
  return (
    <>
      <label htmlFor="quality">{t.watch.quality}</label>
      <select id="quality" value={chosen} onChange={({ target }) => onChoose(Number(target.value))}>
        <option value={automatic}>
          {chosen === automatic && playing ? t.watch.automaticNow(playing) : t.watch.automatic}
        </option>
        {qualities.map(({ index, label }) => (
          <option key={index} value={index}>
            {label}
          </option>
        ))}
      </select>
    </>
  );
}
