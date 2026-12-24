import { useQuery } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import type { Rule } from '../api/client.ts';
import { rulesQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { SelectField } from '../ui/Field.tsx';
import { pageTitle } from '../ui/title.ts';
import { ModerationNav } from './ModerationNav.tsx';
import { RuleForm } from './RuleForm.tsx';
import { RuleRow } from './RuleRow.tsx';
import { kindOrder, noService, ruleFailure, ruleName, type RuleKind } from './rules.ts';
import { Thresholds } from './Thresholds.tsx';
import { useRules } from './useRules.ts';

/** What the moderation service does with the texts and findings of the platform. */
export function RulesPage() {
  const t = useMessages();
  return (
    <main className="page page-wide">
      <title>{pageTitle(t.moderation.rulesTitle)}</title>
      <h1>{t.moderation.rulesAndThresholds}</h1>
      <ModerationNav />
      <p className="lead">{t.moderation.rulesLead}</p>
      <Rules />
      <Thresholds />
    </main>
  );
}

function Rules() {
  const t = useMessages();
  const { data: rules, error, isPending } = useQuery(rulesQuery);
  const notice = useRef<HTMLParagraphElement>(null);
  const [message, setMessage] = useText();

  return (
    <section className="settings-section" aria-labelledby="rules-title">
      <h2 id="rules-title">{t.moderation.textRules}</h2>
      <p>{t.moderation.textRulesLead}</p>
      {isPending && <p role="status">{t.moderation.loadingRules}</p>}
      <div role="alert">
        {error && <p className="form-error">{errorMessage(error, noService)(t)}</p>}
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

type OnDone = (message: Text, isGone?: boolean) => void;

function KindRules({ kind, rules, onDone }: { kind: RuleKind; rules: Rule[]; onDone: OnDone }) {
  const t = useMessages();
  const own = rules.filter((rule) => rule.kind === kind);
  return (
    <>
      <h3 id={`rules-${kind}`}>{t.moderation.kinds[kind].title}</h3>
      {own.length === 0 && <p className="playlist-facts">{t.moderation.noRules}</p>}
      <ul className="rules" aria-labelledby={`rules-${kind}`}>
        {own.map((rule) => (
          <RuleRow key={rule.id} rule={rule} ruleCount={rules.length} onDone={onDone} />
        ))}
      </ul>
    </>
  );
}

function AddRule({ ruleCount, onDone }: { ruleCount: number; onDone: OnDone }) {
  const t = useMessages();
  const [kind, setKind] = useState<RuleKind>('stop_word');
  const [added, setAdded] = useState(0);
  // Only after a rule is added: choosing the kind must not lose the focus.
  const [startsFocused, setStartsFocused] = useState(false);
  const { create } = useRules();
  const { recover401 } = useSignInRedirect();

  return (
    <div className="form-group">
      <SelectField
        label={t.moderation.kind}
        name="kind"
        hint={t.moderation.kinds[kind].about}
        value={kind}
        onChange={({ target }) => {
          const chosen = kindOrder.find((value) => value === target.value);
          if (chosen) setKind(chosen);
          setStartsFocused(false);
        }}
      >
        {kindOrder.map((value) => (
          <option key={value} value={value}>
            {t.moderation.kinds[value].title}
          </option>
        ))}
      </SelectField>
      <RuleForm
        // Another kind has another field; after a rule is added, the next one starts.
        key={`${kind}-${added}`}
        kind={kind}
        submitLabel={t.moderation.addRule}
        startsFocused={startsFocused}
        onSubmit={async (input) => {
          try {
            await create(input);
          } catch (error) {
            return recover401(error) ? undefined : ruleFailure(error, ruleCount);
          }
          onDone((t) => t.moderation.ruleAdded(ruleName(t, input)));
          setAdded((n) => n + 1);
          setStartsFocused(true);
          return undefined;
        }}
      />
    </div>
  );
}
