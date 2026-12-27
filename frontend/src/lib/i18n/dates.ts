import { bg, enUS } from 'date-fns/locale';
import { language } from '.';

/** For date-fns, e.g. "3 days ago" */
export const dateLocale = language === 'bg' ? bg : enUS;
