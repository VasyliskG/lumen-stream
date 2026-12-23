import { useRef, useState, type ReactNode, type SubmitEvent } from 'react';
import type { FieldErrors } from './validation.ts';

export type FormFailure<T> = { fields?: FieldErrors<T>; message?: ReactNode };

type AuthFormProps<T> = {
  title: string;
  submitLabel: string;
  read: (data: FormData) => T;
  validate: (values: T) => FieldErrors<T>;
  /** Sends the form. A returned failure is shown to the user. */
  onSubmit: (values: T) => Promise<FormFailure<T> | undefined>;
  children: (errors: FieldErrors<T>) => ReactNode;
  footer: ReactNode;
};

/** Shared behaviour of the sign-in forms: validation, focus, pending state. */
export function AuthForm<T extends object>(props: AuthFormProps<T>) {
  const { title, submitLabel, read, validate, onSubmit, children, footer } = props;
  const form = useRef<HTMLFormElement>(null);
  const [failure, setFailure] = useState<FormFailure<T>>({});
  const [pending, setPending] = useState(false);

  function show(next: FormFailure<T>) {
    setFailure(next);
    const invalid = Object.keys(next.fields ?? {});
    for (const input of form.current?.querySelectorAll('input') ?? []) {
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
    <main className="stage">
      <title>{`${title} — lumen-stream`}</title>
      <div className="beam">
        <div className="sheet">
          <h1>{title}</h1>
          <form ref={form} noValidate onSubmit={(event) => void submit(event)}>
            {children(failure.fields ?? {})}
            <div role="alert">
              {failure.message && <p className="form-error">{failure.message}</p>}
            </div>
            <button type="submit" className="button button-wide" aria-disabled={pending}>
              {pending ? 'Зачекайте…' : submitLabel}
            </button>
          </form>
          <p className="sheet-footer">{footer}</p>
        </div>
      </div>
    </main>
  );
}
