import { showToast } from '../ui/showToast.ts';
import { useLanguage } from './context.ts';
import { languages } from './languages.ts';

/** Switches to the other language. It is named in that language for those who need it. */
export function LanguageButton() {
  const { language, choose } = useLanguage();
  const other = language === 'uk' ? 'en' : 'uk';
  const { name, shortName } = languages[other];
  return (
    <button
      type="button"
      className="language-button"
      lang={other}
      aria-label={`${shortName}, ${name}`}
      title={name}
      onClick={() => {
        showToast();
        choose(other).catch(() => showToast((t) => t.common.languageFailed));
      }}
    >
      {shortName}
    </button>
  );
}
