import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { api, ApiError, unwrap, type Category } from '../api/client.ts';
import { categoriesQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { pageTitle } from '../ui/title.ts';
import { characters, onlyErrors } from '../ui/validate.ts';
import { useAccessErrors } from './access.ts';
import { LoadError } from './LoadError.tsx';

const maxName = 60;
const slugPattern = /^[a-z0-9-]{2,40}$/;

const nameError = (name: string): Text | undefined =>
  !name || characters(name) > maxName ? (t) => t.admin.nameLength(maxName) : undefined;

export function CategoriesPage() {
  const t = useMessages();
  const { data: categories, error, isPending } = useQuery(categoriesQuery);
  const [message, setMessage] = useText();

  return (
    <>
      <title>{pageTitle(t.admin.categories)}</title>
      <h1>{t.admin.categories}</h1>
      <p className="lead">{t.admin.categoriesLead}</p>
      <AddCategory onDone={setMessage} />
      <p role="status" className="queue-notice">
        {message}
      </p>
      {isPending && <p role="status">{t.admin.loadingCategories}</p>}
      <LoadError error={error} />
      <ul className="rules" aria-label={t.admin.categories}>
        {categories?.map((category) => (
          <CategoryRow key={category.id} category={category} onDone={setMessage} />
        ))}
      </ul>
    </>
  );
}

type OnDone = (message: Text) => void;
type CategoryNames = { name: string; nameEn: string };
type CategoryInput = CategoryNames & { slug: string };

const readNames = (data: FormData): CategoryNames => ({
  name: String(data.get('name') ?? '').trim(),
  nameEn: String(data.get('nameEn') ?? '').trim(),
});

const nameErrors = ({ name, nameEn }: CategoryNames) => ({
  name: nameError(name),
  nameEn: nameError(nameEn),
});

function failureOf(error: unknown): FormFailure<CategoryInput> {
  if (error instanceof ApiError) {
    if (error.status === 409) return { fields: { slug: (t) => t.admin.slugTaken } };
    if (error.status === 400 && (error.fields.name || error.fields.nameEn || error.fields.slug)) {
      return {
        fields: onlyErrors({
          name: error.fields.name ? (t) => t.admin.nameRefused : undefined,
          nameEn: error.fields.nameEn ? (t) => t.admin.nameRefused : undefined,
          slug: error.fields.slug ? (t) => t.admin.slugWrong : undefined,
        }),
      };
    }
  }
  return { message: errorMessage(error) };
}

function AddCategory({ onDone }: { onDone: OnDone }) {
  const t = useMessages();
  const recover = useAccessErrors();
  const save = useSaveCategory();
  const [added, setAdded] = useState(0);

  return (
    <Form<CategoryInput>
      // The form is empty again after a category is added.
      key={added}
      submitLabel={t.admin.addCategory}
      read={(data) => ({
        ...readNames(data),
        slug: String(data.get('slug') ?? '').trim(),
      })}
      validate={({ slug, ...names }) =>
        onlyErrors({
          ...nameErrors(names),
          slug: slugPattern.test(slug) ? undefined : (t) => t.admin.slugWrong,
        })
      }
      onSubmit={async (body) => {
        try {
          await save(await unwrap(api.POST('/admin/categories', { body })));
        } catch (error) {
          return recover(error) ? undefined : failureOf(error);
        }
        onDone((t) => t.admin.categoryAdded(t.common.categoryName(body)));
        setAdded((n) => n + 1);
        return undefined;
      }}
    >
      {(errors) => (
        <>
          <Field
            label={t.admin.categoryName}
            name="name"
            autoComplete="off"
            // Only after a category is added, for the next one.

            autoFocus={added > 0}
            error={errors.name}
          />
          <Field
            label={t.admin.categoryNameEn}
            name="nameEn"
            lang="en"
            autoComplete="off"
            error={errors.nameEn}
          />
          <Field
            label={t.admin.slug}
            name="slug"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            hint={t.admin.slugHint}
            error={errors.slug}
          />
        </>
      )}
    </Form>
  );
}

function CategoryRow({ category, onDone }: { category: Category; onDone: OnDone }) {
  const t = useMessages();
  const recover = useAccessErrors();
  const save = useSaveCategory();
  const [isEdited, setEdited] = useState(false);
  const rename = useRef<HTMLButtonElement>(null);

  function close() {
    setEdited(false);
    // The button appears again after the form is closed.
    setTimeout(() => rename.current?.focus());
  }

  return (
    <li className="rule">
      <p className="rule-value">
        {category.name}
        {category.nameEn && ` / ${category.nameEn}`}
      </p>
      <p className="playlist-facts">{category.slug}</p>
      {!category.nameEn && <p className="playlist-facts">{t.admin.notTranslated}</p>}
      {isEdited ? (
        <Form<CategoryNames>
          submitLabel={t.common.save}
          read={readNames}
          validate={(names) => onlyErrors(nameErrors(names))}
          onSubmit={async (body) => {
            const params = { path: { categoryId: category.id } };
            try {
              await save(
                await unwrap(api.PATCH('/admin/categories/{categoryId}', { params, body })),
              );
            } catch (error) {
              return recover(error) ? undefined : failureOf(error);
            }
            onDone((t) => t.admin.categoryRenamed(t.common.categoryName(body)));
            close();
            return undefined;
          }}
          actions={
            <button type="button" className="link-button" onClick={close}>
              {t.common.cancel}
            </button>
          }
        >
          {(errors) => (
            <>
              <Field
                label={t.admin.categoryName}
                name="name"
                autoComplete="off"
                defaultValue={category.name}
                // The administrator has just asked for this form.
                // eslint-disable-next-line jsx-a11y-x/no-autofocus
                autoFocus
                error={errors.name}
              />
              <Field
                label={t.admin.categoryNameEn}
                name="nameEn"
                lang="en"
                autoComplete="off"
                defaultValue={category.nameEn ?? ''}
                error={errors.nameEn}
              />
            </>
          )}
        </Form>
      ) : (
        <div className="playlist-actions">
          <button
            ref={rename}
            type="button"
            className="link-button"
            aria-label={t.admin.renameCategory(t.common.categoryName(category))}
            onClick={() => setEdited(true)}
          >
            {t.admin.rename}
          </button>
        </div>
      )}
    </li>
  );
}

/** Puts a category into the list. Other pages keep the list until a reload, so the
 * change must get there. */
function useSaveCategory() {
  const queryClient = useQueryClient();
  return async (saved: Category) => {
    await queryClient.cancelQueries(categoriesQuery);
    queryClient.setQueryData(categoriesQuery.queryKey, (old) =>
      old?.some(({ id }) => id === saved.id)
        ? old.map((other) => (other.id === saved.id ? saved : other))
        : old && [...old, saved],
    );
    if (!queryClient.getQueryData(categoriesQuery.queryKey)) {
      await queryClient.invalidateQueries(categoriesQuery);
    }
  };
}
