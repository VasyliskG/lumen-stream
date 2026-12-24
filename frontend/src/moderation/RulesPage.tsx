import { useQuery } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import type { Rule } from '../api/client.ts';
import { rulesQuery } from '../api/queries.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { SelectField } from '../ui/Field.tsx';
import { ModerationNav } from './ModerationNav.tsx';
import { RuleForm } from './RuleForm.tsx';
import { RuleRow } from './RuleRow.tsx';
import { kindOrder, noService, ruleFailure, ruleKinds, ruleName, type RuleKind } from './rules.ts';
import { Thresholds } from './Thresholds.tsx';
import { useRules } from './useRules.ts';

/** What the moderation service does with the texts and findings of the platform. */
export function RulesPage() {
  return (
    <main className="page page-wide">
      <title>Правила модерації — lumen-stream</title>
      <h1>Правила й пороги</h1>
      <ModerationNav />
      <p className="lead">
        Зміни діють для наступних перевірок. Уже опубліковане повторно не перевіряється.
      </p>
      <Rules />
      <Thresholds />
    </main>
  );
}

function Rules() {
  const { data: rules, error, isPending } = useQuery(rulesQuery);
  const notice = useRef<HTMLParagraphElement>(null);
  const [message, setMessage] = useState('');

  return (
    <section className="settings-section" aria-labelledby="rules-title">
      <h2 id="rules-title">Правила для текстів</h2>
      <p>
        Перевіряють назву, опис і теги відео та коментарі. Діє найсуворіше з тих, що спрацювали.
      </p>
      {isPending && <p role="status">Завантажуємо правила…</p>}
      <div role="alert">
        {error && <p className="form-error">{errorMessage(error, noService)}</p>}
      </div>
      {rules && <AddRule ruleCount={rules.length} onDone={setMessage} />}
      <p ref={notice} role="status" tabIndex={-1} className="queue-notice">
        {message}
      </p>
      {rules &&
        kindOrder.map((kind) => (
          <KindRules
            key={kind}
            kind={kind}
            rules={rules}
            onDone={(text, isGone) => {
              setMessage(text);
              // The row disappears together with the focused button.
              if (isGone) notice.current?.focus();
            }}
          />
        ))}
    </section>
  );
}

type OnDone = (message: string, isGone?: boolean) => void;

function KindRules({ kind, rules, onDone }: { kind: RuleKind; rules: Rule[]; onDone: OnDone }) {
  const own = rules.filter((rule) => rule.kind === kind);
  return (
    <>
      <h3 id={`rules-${kind}`}>{ruleKinds[kind].title}</h3>
      {own.length === 0 && <p className="playlist-facts">Таких правил ще немає.</p>}
      <ul className="rules" aria-labelledby={`rules-${kind}`}>
        {own.map((rule) => (
          <RuleRow key={rule.id} rule={rule} ruleCount={rules.length} onDone={onDone} />
        ))}
      </ul>
    </>
  );
}

function AddRule({ ruleCount, onDone }: { ruleCount: number; onDone: OnDone }) {
  const [kind, setKind] = useState<RuleKind>('stop_word');
  const [added, setAdded] = useState(0);
  // Only after a rule is added: choosing the kind must not lose the focus.
  const [startsFocused, setStartsFocused] = useState(false);
  const { create } = useRules();
  const { recover401 } = useSignInRedirect();

  return (
    <div className="form-group">
      <SelectField
        label="Вид правила"
        name="kind"
        hint={ruleKinds[kind].about}
        value={kind}
        onChange={({ target }) => {
          const chosen = kindOrder.find((value) => value === target.value);
          if (chosen) setKind(chosen);
          setStartsFocused(false);
        }}
      >
        {kindOrder.map((value) => (
          <option key={value} value={value}>
            {ruleKinds[value].title}
          </option>
        ))}
      </SelectField>
      <RuleForm
        // Another kind has another field; after a rule is added, the next one starts.
        key={`${kind}-${added}`}
        kind={kind}
        submitLabel="Додати правило"
        startsFocused={startsFocused}
        onSubmit={async (input) => {
          try {
            await create(input);
          } catch (error) {
            return recover401(error) ? undefined : ruleFailure(error, ruleCount);
          }
          onDone(`Додано: ${ruleName(input)}.`);
          setAdded((n) => n + 1);
          setStartsFocused(true);
          return undefined;
        }}
      />
    </div>
  );
}
