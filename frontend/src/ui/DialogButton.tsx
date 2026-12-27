import { useId, useState, type ReactNode } from 'react';

type Props = {
  label: ReactNode;
  /** The label with the name of the object, for screen readers. */
  fullLabel?: string;
  title: string;
  className?: string;
  /** The content exists only while the dialog is open, so a form starts anew. */
  children: (close: () => void) => ReactNode;
};

/** A button that opens a form in a dialog. */
export function DialogButton({
  label,
  fullLabel,
  title,
  className = 'link-button',
  children,
}: Props) {
  // In the state and not in refs, because the content gets a function that uses them.
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  const [dialog, setDialog] = useState<HTMLDialogElement | null>(null);
  const titleId = useId();
  const [isOpen, setOpen] = useState(false);

  function close() {
    dialog?.close();
    setOpen(false);
    button?.focus();
  }

  return (
    <>
      <button
        ref={setButton}
        type="button"
        className={className}
        aria-label={fullLabel}
        onClick={() => {
          setOpen(true);
          dialog?.showModal();
        }}
      >
        {label}
      </button>
      {/* Escape closes the dialog without the function above. */}
      <dialog
        ref={setDialog}
        className="dialog"
        aria-labelledby={titleId}
        onClose={() => setOpen(false)}
      >
        <h2 id={titleId}>{title}</h2>
        {isOpen && children(close)}
      </dialog>
    </>
  );
}
