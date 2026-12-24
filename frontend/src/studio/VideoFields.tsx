import { useQuery } from '@tanstack/react-query';
import type { StudioVideo, VideoInput } from '../api/client.ts';
import { categoriesQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field, SelectField, TextAreaField } from '../ui/Field.tsx';
import type { FieldErrors } from '../ui/Form.tsx';

type VideoFieldsProps = {
  errors: FieldErrors<VideoInput>;
  video?: StudioVideo;
};

/** What the author writes about a video. */
export function VideoFields({ errors, video }: VideoFieldsProps) {
  const { data: categories = [], error } = useQuery(categoriesQuery);
  return (
    <>
      <Field
        label="Назва"
        name="title"
        defaultValue={video?.title}
        maxLength={240}
        error={errors.title}
      />
      <TextAreaField
        label="Опис"
        name="description"
        defaultValue={video?.description}
        error={errors.description}
      />
      <SelectField
        // The default value works only when its option is already in the list.
        key={categories.length}
        label="Категорія"
        name="categoryId"
        defaultValue={video?.categoryId ?? ''}
        error={errors.categoryId ?? (error ? errorMessage(error) : undefined)}
      >
        <option value="" disabled>
          Виберіть зі списку
        </option>
        {categories.map(({ id, name }) => (
          <option key={id} value={id}>
            {name}
          </option>
        ))}
      </SelectField>
      <Field
        label="Теги"
        name="tags"
        hint="Через кому, наприклад: подорожі, карпати"
        defaultValue={video?.tags.join(', ')}
        error={errors.tags}
      />
    </>
  );
}
