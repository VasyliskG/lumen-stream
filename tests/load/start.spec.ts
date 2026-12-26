import { writeFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { newAddress } from '../stack.ts';
import { inParallel, percentile, publishedVideos } from './site.ts';

const runs = 30;
// Waiting for the best quality takes seconds of playback, so only some visits do it.
const runsToBest = 10;
// "Slow 4G" of the developer tools in Chrome.
const slow4G = {
  latency: 562.5,
  downloadThroughput: 180_000,
  uploadThroughput: 84_375,
  offline: false,
};
const networks = { 'no limit': null, 'slow 4G': slow4G };

declare global {
  interface Window {
    firstFrameMs?: number;
  }
}

test('time from opening a page to the first frame', async ({ browser }) => {
  test.setTimeout(15 * 60_000);
  const videos = await publishedVideos();
  const lines = ['network,run,video,ms,best_quality_ms'];
  const toBest: number[] = [];
  for (const [network, conditions] of Object.entries(networks)) {
    // A slow network leaves the processor idle, so three visits do not disturb each other.
    const times = await inParallel(runs, conditions ? 3 : 1, async (run) => {
      // A new context has an empty cache, like the first visit.
      const context = await browser.newContext({
        extraHTTPHeaders: { 'X-Forwarded-For': newAddress() },
      });
      const page = await context.newPage();
      if (conditions) {
        const session = await context.newCDPSession(page);
        await session.send('Network.enable');
        await session.send('Network.emulateNetworkConditions', conditions);
      }
      // The page waits for the button of the player. Here the viewer presses it at
      // once, so the time has no human in it.
      await page.addInitScript(() => {
        new MutationObserver((_changes, observer) => {
          const video = document.querySelector('video');
          if (!video) return;
          observer.disconnect();
          video.muted = true;
          video.autoplay = true;
          video.requestVideoFrameCallback((now) => (window.firstFrameMs = now));
        }).observe(document, { childList: true, subtree: true });
      });
      const video = videos[run % videos.length];
      await page.goto(`/videos/${video?.id}`);
      const frame = await page.waitForFunction(() => window.firstFrameMs, undefined, {
        timeout: 60_000,
      });
      const ms = Number(await frame.jsonValue());
      expect(ms).toBeGreaterThan(0);
      let best = '';
      if (!conditions && run < runsToBest) {
        // The list starts with "automatic", then the best quality. A vertical video has
        // its quality in the width.
        const seen = await page.waitForFunction(
          () => {
            const element = document.querySelector('video');
            const label = document.querySelector('#quality option:nth-child(2)')?.textContent;
            if (!element || !label) return 0;
            const size = Math.min(element.videoWidth, element.videoHeight);
            return size >= Number.parseInt(label) && performance.now();
          },
          undefined,
          { timeout: 60_000 },
        );
        toBest.push(Number(await seen.jsonValue()) - ms);
        best = toBest.at(-1)?.toFixed(0) ?? '';
      }
      lines.push(`${network},${run + 1},${video?.id},${ms.toFixed(0)},${best}`);
      await context.close();
      return ms;
    });
    console.log(
      `| ${network} | ${runs} | ${[0.5, 0.95, 1].map((p) => percentile(times, p).toFixed(0)).join(' | ')} |`,
    );
  }
  console.log(`best quality after the first frame, ms: ${toBest.map((ms) => ms.toFixed(0)).join()}`);
  writeFileSync(new URL('results/start.csv', import.meta.url), `${lines.join('\n')}\n`);
});
