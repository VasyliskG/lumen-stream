import type { ComponentProps, ReactNode } from 'react';
import { Form } from '../ui/Form.tsx';
import { Stage } from './Stage.tsx';

type AuthFormProps<T extends object> = Omit<ComponentProps<typeof Form<T>>, 'actions'> & {
  title: string;
  footer: ReactNode;
};

export function AuthForm<T extends object>({ title, footer, ...form }: AuthFormProps<T>) {
  return (
    <Stage title={title}>
      <Form {...form} />
      <p className="sheet-footer">{footer}</p>
    </Stage>
  );
}
