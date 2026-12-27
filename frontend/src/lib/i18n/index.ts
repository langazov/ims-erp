/**
 * The language of the pages. The English text is the key, bg.ts holds the Bulgarian one.
 * The language is fixed while a page is open; changing it loads the page again. So texts may
 * also be translated where a module is loaded, e.g. in a list of columns.
 */
import { server as serverTexts, texts, values } from './bg';

export type Language = 'en' | 'bg';

export const languages: { value: Language; label: string }[] = [
  { value: 'en', label: 'English' },
  { value: 'bg', label: 'Български' }
];

const STORAGE_KEY = 'language';

function detect(): Language {
  if (typeof window === 'undefined') return 'en';
  const chosen = localStorage.getItem(STORAGE_KEY);
  if (chosen === 'en' || chosen === 'bg') return chosen;
  return navigator.language?.toLowerCase().startsWith('bg') ? 'bg' : 'en';
}

export const language: Language = detect();

/** For dates and numbers */
export const locale = language === 'bg' ? 'bg-BG' : 'en-US';

const bulgarian = language === 'bg';

export function setLanguage(next: Language): void {
  localStorage.setItem(STORAGE_KEY, next);
  if (next !== language) window.location.reload();
}

const fill = (text: string, args: unknown[]): string => text.replace(/\{(\d+)\}/g, (_, n) => String(args[Number(n)] ?? ''));

/**
 * Translates a text. {0}, {1}... stand for the arguments. Where one English word needs different
 * Bulgarian ones, the text ends with ## and a hint, which is not shown: t('Receipt##document').
 */
export function t(text: string, ...args: unknown[]): string {
  return fill((bulgarian && texts[text]) || text.replace(/##\w+$/, ''), args);
}

/** Picks the text for one or for several. {0} is the count. */
export function plural(count: number, one: string, other: string, ...args: unknown[]): string {
  return t(count === 1 ? one : other, count, ...args);
}

/** The gender of the noun that a status describes, which Bulgarian adjectives follow */
export type Gender = 'm' | 'f' | 'n';

/** A status, type or other fixed value of the server in small letters, e.g. "partially paid". */
export function value(name: string | null | undefined, gender: Gender = 'm'): string {
  if (!name) return '';
  const translated = bulgarian ? values[name] : undefined;
  if (!translated) return name.replaceAll('_', ' ');
  return typeof translated === 'string' ? translated : translated[gender];
}

/** Like value, with a capital first letter. */
export function label(name: string | null | undefined, gender: Gender = 'm'): string {
  const text = value(name, gender);
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** An amount with a fixed number of decimals and no currency. */
export function decimal(amount: number, digits = 2): string {
  return amount.toLocaleString(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false });
}

/** Matches a message with arguments, e.g. "{0} is required". Those with more fixed text come first. */
export function patterns(messages: Record<string, string>): { pattern: RegExp; text: string }[] {
  return Object.entries(messages)
    .filter(([message]) => message.includes('{0}'))
    .sort(([a], [b]) => b.replace(/\{\d+\}/g, '').length - a.replace(/\{\d+\}/g, '').length)
    .map(([message, text]) => ({
      pattern: new RegExp(`^${message.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\d+\}/g, '(.+?)')}$`, 's'),
      text
    }));
}

let serverPatterns: ReturnType<typeof patterns> | undefined;

/** Translates a message of the server, such as an error. An unknown one stays in English. */
export function server(message: string): string {
  return bulgarian ? translateServer(message) : message;
}

/**
 * Arguments of a message are translated too, e.g. the name of a field or a status. A status
 * follows an invoice ("платена") unless the text asks for another gender: {0:m}, {0:n}.
 */
export function translateServer(message: string, gender: Gender = 'f'): string {
  for (const separator of ['\n', '; ']) {
    if (message.includes(separator)) {
      // The prefix of a list, as in "before this invoice can be sent: ...", is a message itself.
      const list = /^([^:]+: )(.*)$/s.exec(message);
      const known = list && serverTexts[`${list[1]}{0}`];
      if (known) return known.replace('{0}', () => translateServer(list[2], gender));
      return message.split(separator).map((part) => translateServer(part, gender)).join(separator);
    }
  }
  if (serverTexts[message]) return serverTexts[message];
  const known = values[message];
  if (known) return typeof known === 'string' ? known : known[gender];
  serverPatterns ??= patterns(serverTexts);
  for (const { pattern, text } of serverPatterns) {
    const found = pattern.exec(message);
    if (found) {
      return text.replace(/\{(\d+)(?::([mfn]))?\}/g, (_, n, wanted) => translateServer(found[Number(n) + 1] ?? '', wanted ?? 'f'));
    }
  }
  return message;
}
