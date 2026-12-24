import type { ComponentProps, ReactNode } from 'react';
import { Form } from '../ui/Form.tsx';
import { pageTitle } from '../ui/title.ts';

type AuthFormProps<T extends object> = Omit<ComponentProps<typeof Form<T>>, 'actions'> & {
  title: string;
  footer: ReactNode;
};

/** A form on the lit screen of the sign-in pages. */
export function AuthForm<T extends object>({ title, footer, ...form }: AuthFormProps<T>) {
  return (
    <main className="stage">
      <title>{pageTitle(title)}</title>
      <div className="beam">
        <div className="sheet">
          <h1>{title}</h1>
          <Form {...form} />
          <p className="sheet-footer">{footer}</p>
        </div>
      </div>
    </main>
  );
}
