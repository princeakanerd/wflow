import { describe, expect, it } from 'vitest';
import { LOCALES } from '../lib/format';
import { enIN, interpolate, loadCatalog, type Catalog } from './index';

const localeModules = import.meta.glob<{ default: Record<string, string> }>('./locales/*.json', { eager: true });

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]!).sort();
}

describe('i18n catalogs', () => {
  const expectedKeys = Object.keys(enIN).sort();

  it('provides a catalog for every non-English locale in LOCALES', () => {
    for (const { locale } of LOCALES) {
      if (locale === 'en-IN') continue;
      expect(localeModules[`./locales/${locale}.json`], `missing catalog for ${locale}`).toBeDefined();
    }
  });

  for (const { locale } of LOCALES) {
    if (locale === 'en-IN') continue;

    it(`${locale} has exact key and placeholder parity with en-IN`, () => {
      const mod = localeModules[`./locales/${locale}.json`];
      expect(mod).toBeDefined();
      const catalog = mod!.default;
      const keys = Object.keys(catalog).sort();

      expect(keys).toEqual(expectedKeys);

      for (const key of expectedKeys) {
        const value = catalog[key];
        expect(typeof value, `${locale} ${key}`).toBe('string');
        expect(value!.trim().length, `${locale} ${key} is empty`).toBeGreaterThan(0);
        expect(placeholders(value!), `${locale} ${key} placeholders`).toEqual(
          placeholders(enIN[key as keyof Catalog]),
        );
      }
    });
  }

  it('loads catalogs asynchronously and interpolates placeholders', async () => {
    const hi = await loadCatalog('hi-IN');
    expect(hi['site.openWard']).not.toBe(enIN['site.openWard']);
    expect(interpolate(hi['common.bed'], { n: 3 })).toContain('3');
    expect(interpolate('Hello {name}, bed {n}', { name: 'Meena', n: 2 })).toBe('Hello Meena, bed 2');
  });
});
