import { useState } from 'react';
import { useLanguage } from './context.ts';
import { languages } from './languages.ts';

/** Switches to the other language. It is named in that language for those who need it. */
export function LanguageButton() {
  const { language, messages: t, choose } = useLanguage();
  const [failed, setFailed] = useState(false);
  const other = language === 'uk' ? 'en' : 'uk';
  const { name, shortName } = languages[other];

  return (
    <div className="language">
      <button
        type="button"
        className="language-button"
        lang={other}
        aria-label={name}
        title={name}
        onClick={() => {
          setFailed(false);
          choose(other).catch(() => setFailed(true));
        }}
      >
        {shortName}
      </button>
      {failed && (
        <p role="alert" className="language-error">
          {t.common.languageFailed}
        </p>
      )}
    </div>
  );
}
