import type { Category } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';

const maxTopics = 10;

type Props = {
  categories: Category[];
  chosen: ReadonlySet<number>;
  onChange: (chosen: ReadonlySet<number>) => void;
};

/** Marks for the favourite categories. */
export function TopicChoice({ categories, chosen, onChange }: Props) {
  const t = useMessages();

  function toggle(id: number) {
    const changed = new Set(chosen);
    if (!changed.delete(id)) changed.add(id);
    onChange(changed);
  }

  return (
    <fieldset className="topics">
      <legend>{t.auth.topicsLimit(maxTopics)}</legend>
      {categories.map((category) => (
        <label key={category.id} className="topic">
          <input
            type="checkbox"
            checked={chosen.has(category.id)}
            disabled={chosen.size >= maxTopics && !chosen.has(category.id)}
            onChange={() => toggle(category.id)}
          />
          <span>{t.common.categoryName(category)}</span>
        </label>
      ))}
    </fieldset>
  );
}
