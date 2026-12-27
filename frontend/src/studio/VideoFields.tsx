import { useQuery } from '@tanstack/react-query';
import type { VideoInput } from '../api/client.ts';
import { categoriesQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field, SelectField, TextAreaField } from '../ui/Field.tsx';
import type { FieldErrors } from '../ui/Form.tsx';

type VideoFieldsProps = {
  errors: FieldErrors<VideoInput>;
  /** What the fields have at first. */
  video?: Partial<VideoInput>;
};

/** What the author writes about a video. */
export function VideoFields({ errors, video }: VideoFieldsProps) {
  const t = useMessages();
  const { data: categories = [], error } = useQuery(categoriesQuery);
  return (
    <>
      <Field
        label={t.studio.title}
        name="title"
        defaultValue={video?.title}
        maxLength={240}
        error={errors.title}
      />
      <TextAreaField
        label={t.studio.description}
        name="description"
        defaultValue={video?.description}
        error={errors.description}
      />
      <SelectField
        // The default value works only when its option is already in the list.
        key={categories.length}
        label={t.studio.category}
        name="categoryId"
        defaultValue={video?.categoryId ?? ''}
        error={errors.categoryId ?? (error ? errorMessage(error) : undefined)}
      >
        <option value="" disabled>
          {t.studio.chooseCategory}
        </option>
        {categories.map((category) => (
          <option key={category.id} value={category.id}>
            {t.common.categoryName(category)}
          </option>
        ))}
      </SelectField>
      <Field
        label={t.common.tags}
        name="tags"
        hint={t.studio.tagsHint}
        defaultValue={video?.tags?.join(', ')}
        error={errors.tags}
      />
    </>
  );
}
