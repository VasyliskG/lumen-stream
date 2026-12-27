import { uk } from '../i18n/uk.ts';
import { parseAddress } from './address.ts';

const read = (input: string, allowHttp = false) => {
  const address = parseAddress(input, allowHttp);
  return 'error' in address ? address.error(uk) : address.server;
};

test('a name is enough, and a path is dropped', () => {
  expect(read(' lumen.example.com ')).toBe('https://lumen.example.com');
  expect(read('https://lumen.example.com:8443/videos?q=1')).toBe('https://lumen.example.com:8443');
});

test('plain HTTP works only in the development version', () => {
  expect(read('http://192.168.0.10:3000')).toBe(uk.mobile.serverInsecure);
  expect(read('http://192.168.0.10:3000', true)).toBe('http://192.168.0.10:3000');
  expect(read('192.168.0.10:3000', true)).toBe('http://192.168.0.10:3000');
});

test.each(['', '   ', 'two words', 'ftp://lumen.example.com', 'https://user:pass@example.com'])(
  'refuses "%s"',
  (input) => {
    expect(read(input, true)).toBe(uk.mobile.serverWrong);
  },
);
