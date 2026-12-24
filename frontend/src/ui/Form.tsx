import { useRef, useState, type ReactNode, type SubmitEvent } from 'react';
import { useMessages } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';

export type FieldErrors<T> = Partial<Record<keyof T, Text>>;
export type FormFailure<T> = { fields?: FieldErrors<T>; message?: Text<ReactNode> };

type FormProps<T> = {
  submitLabel: string;
  read: (data: FormData) => T;
  validate: (values: T) => FieldErrors<T>;
  /** Sends the form. A returned failure is shown to the user. */
  onSubmit: (values: T) => Promise<FormFailure<T> | undefined>;
  children: (errors: FieldErrors<T>) => ReactNode;
  /** Links or buttons beside the submit button. */
  actions?: ReactNode;
};

/** Shared behaviour of forms: validation, focus on the first error, pending state. */
export function Form<T extends object>(props: FormProps<T>) {
  const { submitLabel, read, validate, onSubmit, children, actions } = props;
  const t = useMessages();
  const form = useRef<HTMLFormElement>(null);
  const [failure, setFailure] = useState<FormFailure<T>>({});
  const [pending, setPending] = useState(false);

  function show(next: FormFailure<T>) {
    setFailure(next);
    const invalid = Object.keys(next.fields ?? {});
    const inputs = form.current?.querySelectorAll<HTMLInputElement>('input, textarea, select');
    for (const input of inputs ?? []) {
      if (invalid.includes(input.name)) {
        input.focus();
        return;
      }
    }
  }

  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const values = read(new FormData(event.currentTarget));
    const fields = validate(values);
    if (Object.keys(fields).length > 0) {
      show({ fields });
      return;
    }
    setFailure({});
    setPending(true);
    const result = await onSubmit(values);
    setPending(false);
    if (result) show(result);
  }

  return (
    <form ref={form} className="form" noValidate onSubmit={(event) => void submit(event)}>
      {children(failure.fields ?? {})}
      <div role="alert">
        {failure.message && <p className="form-error">{failure.message(t)}</p>}
      </div>
      <div className="form-actions">
        <button type="submit" className="button" aria-disabled={pending}>
          {pending ? t.common.wait : submitLabel}
        </button>
        {actions}
      </div>
    </form>
  );
}
