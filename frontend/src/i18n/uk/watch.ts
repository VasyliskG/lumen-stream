import { count, format } from './format.ts';

/** Whole hours, minutes and seconds in words, for screen readers. */
function time(seconds: number): string {
  const parts = [
    { n: Math.floor(seconds / 3600), forms: { one: 'година', few: 'години', many: 'годин' } },
    { n: Math.floor(seconds / 60) % 60, forms: { one: 'хвилина', few: 'хвилини', many: 'хвилин' } },
    { n: seconds % 60, forms: { one: 'секунда', few: 'секунди', many: 'секунд' } },
  ].filter(({ n }) => n > 0);
  return parts.map(({ n, forms }) => count(n, forms)).join(' ') || '0 секунд';
}

export const watch = {
  playbackFailed: 'Відео не вдалося відтворити.',
  quality: 'Якість',
  automatic: 'Автоматично',
  automaticNow: (quality: string) => `Автоматично (${quality})`,
  position: 'Перемотування',
  positionOf: (seconds: number, total: number) => `${time(seconds)}, усього ${time(total)}`,
  player: 'Відеоплеєр',
  play: 'Пуск',
  pause: 'Пауза',
  mute: 'Вимкнути звук',
  unmute: 'Увімкнути звук',
  volume: 'Гучність',
  subtitles: 'Субтитри',
  subtitlesAutomatic: 'Субтитри (автоматичні)',
  subtitlesAutomaticNote: 'Субтитри автоматичні, у них можуть бути помилки',
  subtitlesFailed: 'Субтитри не вдалося завантажити',
  settings: 'Швидкість і якість',
  speed: 'Швидкість',
  speedOf: (rate: number) => (rate === 1 ? 'Звичайна' : `${format.number(rate)}×`),
  pictureInPicture: 'Картинка в картинці',
  wide: 'Широкий режим',
  fullscreen: 'На весь екран',
  exitFullscreen: 'Вийти з повного екрана',
  jump: (seconds: number) => `${seconds > 0 ? '+' : '−'}${format.number(Math.abs(seconds))} с`,
  keys: 'Клавіші плеєра',
  keyList: [
    { keys: 'Пробіл, K', action: 'Пуск і пауза' },
    { keys: '← →', action: '5 секунд назад і вперед' },
    { keys: 'J, L', action: '10 секунд назад і вперед' },
    { keys: '0–9', action: 'Від початку до 90 % відео' },
    { keys: '↑ ↓', action: 'Гучність, коли вибрано плеєр' },
    { keys: 'M', action: 'Вимкнути або ввімкнути звук' },
    { keys: 'F', action: 'На весь екран' },
    { keys: 'C', action: 'Увімкнути або вимкнути субтитри' },
  ],
  next: 'Далі',
  replay: 'Дивитися ще раз',
  showDescription: 'Показати весь опис',
  hideDescription: 'Згорнути опис',
  actions: 'Дії з відео',
  playlistPlace: (place: number, total: number) =>
    `${format.number(place)} з ${format.number(total)}`,
  notPublished: 'Відео ще не опубліковане: його бачать лише автор і модератори.',
  editVideo: 'Редагувати',
  similar: 'Схожі відео',
  similarFailed: 'Схожі відео не вдалося завантажити.',
};
