import { expect, test } from './fixtures';
import { resetWard } from './helpers';

// Every page reads in the nurse's language: no English sentence is left
// on screen (names, units, product names and codes aside). One script of
// each family: Devanagari, Tamil, Bengali and right-to-left Urdu.
const PAGES = ['/app', '/app/bed/3', '/app/bed/4', '/app/handover', '/app/follow-up', '/app/system'];
const ALLOW = /^(Pehli Saans|District Hospital Sitapur( · demo)?|Sunita|Rukhsana|Meena|Pooja|SIM|IST|[A-Z]{2,}|v?\d.*)$|Wispr Flow|API key|https?:\/\/|llama\.cpp|OpenAI/;

for (const locale of ['hi-IN', 'ta-IN', 'bn-IN', 'ur-IN']) {
  test(`every page is in ${locale}`, async ({ page, request }) => {
    test.setTimeout(60_000);
    await resetWard(request);
    await page.addInitScript((l) => localStorage.setItem('pehli.language', l), locale);
    const left: string[] = [];
    for (const path of PAGES) {
      await page.goto(path);
      await page.waitForLoadState('networkidle');
      const texts = await page.evaluate(() => {
        const out: string[] = [];
        const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          const el = n.parentElement;
          // The mother's own messages are in her language, by design.
          if (!el || el.closest('script,style,[aria-hidden="true"],option,[lang]:not(html)')) continue;
          const s = (n.textContent ?? '').trim();
          if (s && el.offsetParent !== null) out.push(s);
        }
        for (const el of document.querySelectorAll('[aria-label],[placeholder]')) {
          for (const a of ['aria-label', 'placeholder']) {
            const v = el.getAttribute(a);
            if (v && !el.closest('[lang]:not(html)')) out.push(v);
          }
        }
        return out;
      });
      for (const s of texts) {
        if ((s.match(/\b(?![A-Z]{2,}\b)[A-Za-z]{3,}/g) ?? []).length >= 2 && !ALLOW.test(s)) left.push(`${path}: ${s.slice(0, 100)}`);
      }
    }
    expect([...new Set(left)]).toEqual([]);
  });
}
