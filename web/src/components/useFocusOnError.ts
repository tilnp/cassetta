import { useEffect, type RefObject } from "react";

// useFocusOnError gives the focus to the form's field to correct, by its name, once its error is there to be read out with it: when the field
// changes, and with each new error of the server.
export function useFocusOnError(
  form: RefObject<HTMLFormElement | null>,
  field: string | undefined,
  error: unknown,
) {
  useEffect(() => {
    const input = field && form.current?.elements.namedItem(field);
    if (input instanceof HTMLInputElement) input.focus();
  }, [form, field, error]);
}
