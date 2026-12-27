import { t } from '$lib/i18n';
import { getCategories } from '$lib/shared/api/products';

/** Categories for a select box. A product stores the slug. `current` stays available even if its category is gone. */
export async function categoryOptions(current = ''): Promise<{ value: string; label: string }[]> {
  const categories = await getCategories().catch(() => []);
  const options = categories
    .filter((category) => category.status === 'active' || category.slug === current)
    .map((category) => ({ value: category.slug, label: category.name }));
  if (current && !options.some((option) => option.value === current)) options.push({ value: current, label: current });
  return [{ value: '', label: t('No category') }, ...options];
}
