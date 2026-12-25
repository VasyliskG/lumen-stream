export const history = {
  loading: 'Завантажуємо історію…',
  empty: 'Тут з’являться відео, які ви дивилися.',
  finished: 'Переглянуто до кінця',
  stoppedAt: (time: string) => `Зупинка на ${time}`,
  removeVideo: (title: string) => `Прибрати «${title}» з історії`,
  clear: 'Очистити історію',
  clearQuestion: 'Очистити всю історію?',
  clearText: 'Список переглянутих відео й місця зупинки буде видалено. Повернути їх не можна.',
  clearConfirm: 'Очистити',
};
