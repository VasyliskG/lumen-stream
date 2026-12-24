import { useMutation } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import type { Rule, RuleInput } from '../api/client.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FormFailure } from '../ui/Form.tsx';
import { RuleForm } from './RuleForm.tsx';
import { actionLabels, noService, ruleFailure, ruleName } from './rules.ts';
import { RuleChanged, useRules } from './useRules.ts';

type Props = {
  rule: Rule;
  ruleCount: number;
  /** Tells the moderator what has happened. `isGone` means that the row disappears. */
  onDone: (message: string, isGone?: boolean) => void;
};

const facts = ({ action, isEnabled }: Rule) =>
  `${actionLabels[action]} · ${isEnabled ? 'увімкнено' : 'вимкнено'}`;

export function RuleRow({ rule, ruleCount, onDone }: Props) {
  // The rule that the open form started from.
  const [edited, setEdited] = useState<Rule | null>(null);
  const change = useRef<HTMLButtonElement>(null);
  const rules = useRules();
  const { recover401 } = useSignInRedirect();
  const name = ruleName(rule);

  function gone() {
    onDone(`Правило ${name} вже видалили.`, true);
  }

  function close() {
    setEdited(null);
    // The button appears again after the form is closed.
    setTimeout(() => change.current?.focus());
  }

  async function save(seen: Rule, input: RuleInput): Promise<FormFailure<RuleInput> | undefined> {
    try {
      await rules.update(seen, input);
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof RuleChanged) {
        if (!error.current) {
          gone();
          return undefined;
        }
        setEdited(error.current);
        return {
          message: `Поки ви редагували, правило змінили. Зараз: ${ruleName(error.current)}, ${facts(error.current)}. Збережіть ще раз, щоб замінити його своїм.`,
        };
      }
      return ruleFailure(error, ruleCount);
    }
    onDone(`Збережено: ${ruleName(input)}.`);
    close();
    return undefined;
  }

  const toggle = useMutation({
    mutationFn: () => {
      const { kind, value, action, isEnabled } = rule;
      return rules.update(rule, { kind, value, action, isEnabled: !isEnabled });
    },
    onSuccess: () => onDone(`${rule.isEnabled ? 'Вимкнено' : 'Увімкнено'}: ${name}.`),
    onError: (error) => {
      if (!recover401(error) && error instanceof RuleChanged && !error.current) gone();
    },
  });

  return (
    <li className={`rule${rule.isEnabled ? '' : ' rule-off'}`}>
      <p className="rule-value">{name}</p>
      <p className="playlist-facts">{facts(rule)}</p>
      {edited ? (
        <RuleForm
          kind={edited.kind}
          rule={edited}
          submitLabel="Зберегти"
          startsFocused
          onSubmit={(input) => save(edited, input)}
          actions={
            <button type="button" className="link-button" onClick={close}>
              Скасувати
            </button>
          }
        />
      ) : (
        <>
          <div className="playlist-actions">
            <button
              ref={change}
              type="button"
              className="link-button"
              aria-label={`Змінити: ${name}`}
              onClick={() => {
                toggle.reset();
                setEdited(rule);
              }}
            >
              Змінити
            </button>
            {/* aria-disabled keeps the focus on the button. */}
            <button
              type="button"
              className="link-button"
              aria-label={`${rule.isEnabled ? 'Вимкнути' : 'Увімкнути'}: ${name}`}
              aria-disabled={toggle.isPending}
              onClick={() => {
                if (!toggle.isPending) toggle.mutate();
              }}
            >
              {rule.isEnabled ? 'Вимкнути' : 'Увімкнути'}
            </button>
            <DeleteRule rule={rule} onDeleted={() => onDone(`Видалено: ${name}.`, true)} />
          </div>
          <div role="alert">
            {toggle.error && <p className="form-error">{toggleError(toggle.error)}</p>}
          </div>
        </>
      )}
    </li>
  );
}

function toggleError(error: Error): string {
  if (error instanceof RuleChanged) {
    return 'Правило тим часом змінили. Перевірте його й спробуйте ще раз.';
  }
  return errorMessage(error, noService);
}

function DeleteRule({ rule, onDeleted }: { rule: Rule; onDeleted: () => void }) {
  const { recover401 } = useSignInRedirect();
  const rules = useRules();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const name = ruleName(rule);
  const remove = useMutation({
    mutationFn: () => rules.remove(rule.id),
    // Not in the options of mutate: the row is gone by then and would not call them.
    onSuccess: () => {
      // Nothing behind an open dialog can take the focus.
      dialog.current?.close();
      onDeleted();
    },
    onError: (error) => {
      recover401(error);
    },
  });

  return (
    <>
      <button
        type="button"
        className="link-button danger"
        aria-label={`Видалити: ${name}`}
        onClick={() => {
          remove.reset();
          dialog.current?.showModal();
        }}
      >
        Видалити
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>Видалити правило {name}?</h2>
        <p>Якщо правило ще може знадобитися, його можна просто вимкнути.</p>
        <div role="alert">
          {remove.error && <p className="form-error">{errorMessage(remove.error, noService)}</p>}
        </div>
        <div className="form-actions">
          <button
            type="button"
            className="button button-danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            Видалити
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            Залишити
          </button>
        </div>
      </dialog>
    </>
  );
}
