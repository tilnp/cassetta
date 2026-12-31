import {
  useId,
  type InputHTMLAttributes,
  type ReactNode,
  type Ref,
  type SelectHTMLAttributes,
} from "react";

import { AlertIcon } from "./icons";

// Inputs (docs/design.md): 36 px (40 px and 16 px text on phones, so focusing doesn't zoom), the label above, help
// and error below; an error turns the edge danger and names the problem with an icon, not only a color.
const control =
  "border-control-border bg-surface text-fg aria-invalid:border-danger min-h-10 rounded-md border px-3 py-1.5 text-base md:min-h-9 md:text-sm disabled:opacity-60";

function FieldError({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} className="text-danger flex items-center gap-1.5 text-[0.8125rem]">
      <AlertIcon size={16} />
      {children}
    </p>
  );
}

interface FieldProps extends Omit<InputHTMLAttributes<HTMLInputElement>, "id"> {
  label: string;
  error?: string | undefined;
  hint?: ReactNode;
}

// TextField is a labelled input; its hint and error are tied to it with aria-describedby, and an error marks it
// aria-invalid, so a screen reader reads why it was refused.
export function TextField({ label, error, hint, className = "", ...input }: FieldProps) {
  const id = useId();
  const hintId = `${id}-hint`;
  const errorId = `${id}-error`;
  const describedBy =
    [hint ? hintId : "", error ? errorId : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div className={`flex flex-col gap-1 ${className}`}>
      <label htmlFor={id} className="text-[0.8125rem] font-medium">
        {label}
      </label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={control}
        {...input}
      />
      {hint && (
        <p id={hintId} className="text-muted text-[0.8125rem]">
          {hint}
        </p>
      )}
      {error && <FieldError id={errorId}>{error}</FieldError>}
    </div>
  );
}

// FormMessage is a form's error; its id ties it to the fields it is about (their aria-describedby).
export function FormMessage({ id, children }: { id?: string; children: ReactNode }) {
  return (
    <p id={id} role="alert" className="text-danger flex items-center gap-1.5 text-sm">
      <AlertIcon size={16} />
      {children}
    </p>
  );
}

interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, "id"> {
  label: string;
  error?: string | undefined;
  children: ReactNode;
}

export function SelectField({ label, error, children, className = "", ...select }: SelectProps) {
  const id = useId();
  const errorId = `${id}-error`;
  return (
    <div className={`flex flex-col gap-1 ${className}`}>
      <label htmlFor={id} className="text-[0.8125rem] font-medium">
        {label}
      </label>
      <select
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
        className={control}
        {...select}
      >
        {children}
      </select>
      {error && <FieldError id={errorId}>{error}</FieldError>}
    </div>
  );
}

// CheckboxField is a labelled checkbox; a hint sits under its label and is tied to it with aria-describedby. help is
// a HelpButton beside the label, not in it: the name stays the label.
export function CheckboxField({
  label,
  hint,
  help,
  className = "",
  ...input
}: Omit<InputHTMLAttributes<HTMLInputElement>, "type" | "id"> & {
  label: string;
  hint?: ReactNode;
  help?: ReactNode;
  ref?: Ref<HTMLInputElement>;
}) {
  const id = useId();
  const hintId = `${id}-hint`;
  return (
    <div className={`flex min-h-8 gap-2 ${hint ? "items-start" : "items-center"} ${className}`}>
      <input
        id={id}
        type="checkbox"
        aria-describedby={hint ? hintId : undefined}
        className={`accent-accent size-4 shrink-0 ${hint ? "mt-0.5" : ""}`}
        {...input}
      />
      <div className="flex flex-col gap-0.5">
        <div className="flex items-center gap-1">
          <label htmlFor={id} className="text-sm">
            {label}
          </label>
          {help}
        </div>
        {hint && (
          <p id={hintId} className="text-muted text-[0.8125rem]">
            {hint}
          </p>
        )}
      </div>
    </div>
  );
}
