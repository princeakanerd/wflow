import { test as base, expect, type Page } from '@playwright/test';

/**
 * Speech is tested without being heard. On macOS, Chrome sends
 * speechSynthesis to the system voice, which plays through the speakers even
 * when the browser is headless (and --mute-audio does not reach it). So every
 * page replaces speechSynthesis.speak with a silent recorder, and media
 * elements start muted. Tests read what would have been said with spoken().
 */
export const test = base.extend({
  page: async ({ page }, provide) => {
    await page.addInitScript(() => {
      const w = window as unknown as { __spoken: { text: string; lang: string }[] };
      w.__spoken = [];
      if ('speechSynthesis' in window) {
        window.speechSynthesis.speak = (u: SpeechSynthesisUtterance) => {
          w.__spoken.push({ text: u.text, lang: u.lang });
          // Finish at once, as a real utterance would, so the app moves on.
          setTimeout(() => u.dispatchEvent(new Event('end')), 0);
        };
      }
      const play = HTMLMediaElement.prototype.play;
      HTMLMediaElement.prototype.play = function (this: HTMLMediaElement) {
        this.muted = true;
        this.volume = 0;
        return play.call(this);
      };
    });
    await provide(page);
  },
});

/** What the page asked the browser to say, in order. */
export async function spoken(page: Page): Promise<{ text: string; lang: string }[]> {
  return page.evaluate(() => (window as unknown as { __spoken: { text: string; lang: string }[] }).__spoken);
}

export { expect };
export type { Page };
