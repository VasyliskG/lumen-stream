import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type Category } from '../api/client.ts';
import { categoriesQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { Cell, DataTable } from '../ui/DataTable.tsx';
import { DialogButton } from '../ui/DialogButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { characters, onlyErrors } from '../ui/validate.ts';
import { useAccessErrors } from './access.ts';
import { AdminTabs } from './AdminTabs.tsx';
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
      <PageHead
        title={t.admin.categories}
        actions={
          <DialogButton label={t.admin.addCategory} title={t.admin.newCategory} className="button">
            {(close) => (
              <AddCategory
                onDone={(text) => {
                  setMessage(text);
                  close();
                }}
                onCancel={close}
              />
            )}
          </DialogButton>
        }
        tabs={<AdminTabs />}
      />
      <p className="lead">{t.admin.categoriesLead}</p>
      <p role="status" className="queue-notice">
        {message}
      </p>
      {isPending && <p role="status">{t.admin.loadingCategories}</p>}
      <LoadError error={error} />
      {categories && categories.length > 0 && (
        <DataTable
          label={t.admin.categories}
          columns={[t.admin.categoryName, t.admin.categoryNameEn, t.admin.slug, t.common.actions]}
        >
          {categories.map((category) => (
            <CategoryRow key={category.id} category={category} onDone={setMessage} />
          ))}
        </DataTable>
      )}
    </>
  );
}

type OnDone = (message: Text) => void;
type FormProps = { onDone: OnDone; onCancel: () => void };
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

function AddCategory({ onDone, onCancel }: FormProps) {
  const t = useMessages();
  const recover = useAccessErrors();
  const save = useSaveCategory();

  return (
    <Form<CategoryInput>
      submitLabel={t.admin.add}
      actions={
        <button type="button" className="link-button" onClick={onCancel}>
          {t.common.cancel}
        </button>
      }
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
        return undefined;
      }}
    >
      {(errors) => (
        <>
          <Field label={t.admin.categoryName} name="name" autoComplete="off" error={errors.name} />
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
  const title = t.admin.renameCategory(t.common.categoryName(category));
  return (
    <tr>
      <Cell column={t.admin.categoryName} isMain>
        {category.name}
      </Cell>
      <Cell column={t.admin.categoryNameEn}>{category.nameEn ?? t.admin.notTranslated}</Cell>
      <Cell column={t.admin.slug}>{category.slug}</Cell>
      <Cell column={t.common.actions}>
        <DialogButton label={t.admin.rename} fullLabel={title} title={title}>
          {(close) => (
            <RenameCategory
              category={category}
              onDone={(text) => {
                onDone(text);
                close();
              }}
              onCancel={close}
            />
          )}
        </DialogButton>
      </Cell>
    </tr>
  );
}

function RenameCategory({ category, onDone, onCancel }: FormProps & { category: Category }) {
  const t = useMessages();
  const recover = useAccessErrors();
  const save = useSaveCategory();
  return (
    <Form<CategoryNames>
      submitLabel={t.common.save}
      read={readNames}
      validate={(names) => onlyErrors(nameErrors(names))}
      onSubmit={async (body) => {
        const params = { path: { categoryId: category.id } };
        try {
          await save(await unwrap(api.PATCH('/admin/categories/{categoryId}', { params, body })));
        } catch (error) {
          return recover(error) ? undefined : failureOf(error);
        }
        onDone((t) => t.admin.categoryRenamed(t.common.categoryName(body)));
        return undefined;
      }}
      actions={
        <button type="button" className="link-button" onClick={onCancel}>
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
