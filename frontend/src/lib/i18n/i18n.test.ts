import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { server as serverTexts, texts, values } from './bg';
import { translateServer } from '.';

function files(folder: string, wanted: RegExp): string[] {
  return readdirSync(folder, { recursive: true, encoding: 'utf8' })
    .filter((name) => wanted.test(name) && !/\.test\.ts$|_test\.go$/.test(name))
    .map((name) => join(folder, name));
}

const placeholders = (text: string) => [...new Set(text.match(/\{\d+/g) ?? [])].sort();
const unescape = (text: string) => text.replace(/\\(.)/g, (_, c) => (c === 'n' ? '\n' : c));

/** Every text that the pages pass to t() and plural() */
function usedTexts(): Map<string, string> {
  const literal = `'((?:[^'\\\\]|\\\\.)*)'`;
  const calls = [new RegExp(`(?<![\\w.$])t\\(\\s*${literal}`, 'g'), new RegExp(`(?<![\\w.$])plural\\([^']*?,\\s*${literal},\\s*${literal}`, 'g')];
  const used = new Map<string, string>();
  for (const file of files('src', /\.(svelte|ts)$/)) {
    if (file.includes('i18n')) continue;
    const source = readFileSync(file, 'utf8');
    for (const call of calls) {
      for (const [, ...found] of source.matchAll(call)) found.forEach((text) => used.set(unescape(text), file));
    }
  }
  return used;
}

/** Texts that are the same in Bulgarian */
const untranslated = /^(BG\d+|\d+:BG\d+)$/;

describe('Bulgarian texts', () => {
  const used = usedTexts();

  it('cover every text of the pages', () => {
    expect(used.size).toBeGreaterThan(1000);
    const missing = [...used].filter(([text]) => !(text in texts) && !untranslated.test(text)).map(([text, file]) => `${file}: ${text}`);
    expect(missing).toEqual([]);
  });

  it('have no leftovers', () => {
    expect(Object.keys(texts).filter((text) => !used.has(text))).toEqual([]);
  });

  it('keep the arguments', () => {
    const wrong = [...Object.entries(texts), ...Object.entries(serverTexts)].filter(
      ([english, bulgarian]) => placeholders(english).join() !== placeholders(bulgarian).join()
    );
    expect(wrong).toEqual([]);
  });

  it('are in Bulgarian', () => {
    const same = new Set(['ERP System v1.0.0', 'you@example.com', 'category-slug', 'Enter', 'IBAN']);
    const english = Object.entries(texts).filter(([text, bulgarian]) => !same.has(text) && !/[а-я]/i.test(bulgarian) && /[a-z]{4,}/i.test(bulgarian));
    expect(english).toEqual([]);
  });

  const internal = join('..', 'internal');
  it.skipIf(!existsSync(internal))('cover the error messages of the server', () => {
    const literal = '"((?:[^"\\\\]|\\\\.)*)"';
    const calls = [
      new RegExp(`apperr\\.(?!InternalError)\\w+\\(\\s*${literal}`, 'g'),
      new RegExp(`\\bneed\\([^\\n]*?, ${literal}`, 'g'),
      new RegExp(`\\bproblem\\([^\\n]*?, ${literal}`, 'g')
    ];
    const known = new Set([...Object.keys(values), ...Object.keys(serverTexts)].map((text) => text.replace(/\{\d+\}/g, '{}')));
    const missing: string[] = [];
    let count = 0;
    for (const folder of ['api', 'auth', 'bank', 'domain', 'einvoice', 'httpapi', 'payments']) {
      for (const file of files(join(internal, folder), /\.go$/)) {
        const source = readFileSync(file, 'utf8');
        for (const call of calls) {
          for (const [, found] of source.matchAll(call)) {
            const text = unescape(found).replace('%q', '"%s"').replace(/%[+]?[a-z]/g, '{}').replaceAll('%%', '%');
            count++;
            if (!known.has(text) && text !== '{}') missing.push(`${file}: ${text}`);
          }
        }
      }
    }
    expect(count).toBeGreaterThan(200);
    expect(missing).toEqual([]);
  });
});

describe('translateServer', () => {
  it.each([
    ['sign in to continue', 'влезте, за да продължите'],
    ['name is required', 'име: полето е задължително'],
    ['not enough stock of Coffee (beans)', 'няма достатъчна наличност от Coffee (beans)'],
    ['item 2: unit price is required', 'ред 2: единичната цена е задължителна'],
    ['this invoice is already paid', 'фактурата вече е със статус „платена“'],
    ['this payment is refunded', 'плащането е със статус „възстановено“'],
    ['the client Acme is suspended', 'клиентът Acme е със статус „спрян“'],
    ['only 12.50 EUR is due on this invoice', 'по тази фактура се дължат само 12.50 EUR'],
    [
      'before this invoice can be sent: item 1 has no VAT, choose the reason; item 2 has no VAT, choose the reason',
      'преди да изпратите фактурата: ред 1 е без ДДС, изберете причината; ред 2 е без ДДС, изберете причината'
    ],
    [
      'check and confirm the warnings first: The document has no items.\nThe VAT is 5 but its parts add up to 6.',
      'първо проверете и потвърдете предупрежденията: Документът няма редове.\nДДС е 5, а сборът на частите е 6.'
    ],
    ['a message nobody translated', 'a message nobody translated']
  ])('%s', (english, bulgarian) => expect(translateServer(english)).toBe(bulgarian));
});

describe('language', () => {
  afterEach(() => {
    localStorage.clear();
    vi.restoreAllMocks();
    vi.resetModules();
  });

  async function load(chosen?: string) {
    if (chosen) localStorage.setItem('language', chosen);
    vi.resetModules();
    return import('.');
  }

  it('is English unless something else is known', async () => {
    const i18n = await load();
    expect(i18n.language).toBe('en');
    expect(i18n.t('Receipt##document')).toBe('Receipt');
    expect(i18n.plural(1, '{0} item', '{0} items')).toBe('1 item');
    expect(i18n.value('partially_paid')).toBe('partially paid');
    expect(i18n.server('sign in to continue')).toBe('sign in to continue');
    expect(i18n.decimal(1234.5)).toBe('1234.50');
  });

  it('follows the browser', async () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('bg-BG');
    expect((await load()).language).toBe('bg');
    expect((await load('en')).language).toBe('en');
  });

  it('can be Bulgarian', async () => {
    const i18n = await load('bg');
    expect(i18n.locale).toBe('bg-BG');
    expect(i18n.t('Settings')).toBe('Настройки');
    expect(i18n.t('Edit {0}', '$& Ltd')).toBe('Редактиране на $& Ltd');
    expect(i18n.plural(3, '{0} item', '{0} items')).toBe('3 артикула');
    expect([i18n.value('paid', 'f'), i18n.value('paid', 'n'), i18n.label('paid')]).toEqual(['платена', 'платено', 'Платен']);
    expect(i18n.value('unknown_state')).toBe('unknown state');
    expect(i18n.value(undefined)).toBe('');
    expect(i18n.server('sign in to continue')).toBe('влезте, за да продължите');
    expect(i18n.decimal(1234.5)).toBe('1234,50');
  });

  it('has a value for each gender or one for all', () => {
    for (const forms of Object.values(values)) {
      if (typeof forms !== 'string') expect(Object.values(forms).every(Boolean)).toBe(true);
    }
  });
});
