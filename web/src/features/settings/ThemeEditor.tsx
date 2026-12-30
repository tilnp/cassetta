import { useRef, useState, type SubmitEvent } from "react";

import { ApiError } from "../../api/errors";
import { genericFailure } from "../../api/messages";
import { fieldErrors } from "../../api/problems";
import { useIsAdmin } from "../../api/session";
import { FormDialog } from "../../components/Dialog";
import { FormMessage, TextField } from "../../components/form";
import { AlertIcon } from "../../components/icons";
import { Button } from "../../components/ui";
import { useFocusOnError } from "../../components/useFocusOnError";
import type { ColorName, Colors } from "../../theme/colors";
import { isName, MAX_NAME } from "../../theme/own";
import { ColorChoice, ColorFields } from "./ColorControls";
import { ThemeSample } from "./ThemeSample";
import { FULL, NAME_ERRORS, readings } from "./themeTexts";

// A Draft is a theme that is being made or changed.
export interface Draft {
  name: string;
  colors: Colors;
}

// TooManyThemes is why a browser that has as many as there can be doesn't keep another one.
export class TooManyThemes extends Error {}

const same = (a: Draft, b: Draft) => JSON.stringify(a) === JSON.stringify(b);

// nameError is the rule a name breaks, as the server names it (internal/domain/theme).
const nameRule = (name: string) =>
  name === ""
    ? "minLength"
    : Array.from(name).length > MAX_NAME
      ? "maxLength"
      : isName(name)
        ? undefined
        : "pattern";

// ThemeEditor makes or changes a theme of one's own (docs/design.md, Settings; ADR-0035). The page behind keeps its colors until the theme is saved: only the
// sample, which stays in view above the fields, has the new ones.
export function ThemeEditor({
  title,
  start,
  note,
  onSave,
  onClose,
  returnFocus,
}: {
  title: string;
  start: Draft;
  note: string;
  onSave: (draft: Draft) => Promise<unknown>;
  onClose: () => void;
  returnFocus: () => void;
}) {
  const admin = useIsAdmin();
  const form = useRef<HTMLFormElement>(null);
  const [draft, setDraft] = useState(start);
  const [selected, setSelected] = useState<ColorName>("background");
  const [typing, setTyping] = useState(false); // the hex code is none
  const [resets, setResets] = useState(0);
  const [tried, setTried] = useState({ times: 0, field: "" });
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<unknown>();

  const name = draft.name.trim();
  const refusedName = fieldErrors(failure).get("/name");
  const brokenName = tried.times > 0 ? nameRule(name) : undefined;
  const weak = readings(draft.colors);
  const refused = weak.filter((r) => r.refused);
  const atField = refused.find((r) => r.color === selected);
  useFocusOnError(form, tried.field, tried);

  const change = (next: Partial<Draft>) => {
    setDraft((old) => ({ ...old, ...next }));
    setFailure(undefined);
  };

  async function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    const field = nameRule(name) ? "name" : typing || refused.length > 0 ? "hex" : "";
    setTried((old) => ({ times: old.times + 1, field }));
    if (field === "hex" && !typing && !atField && refused[0]) setSelected(refused[0].color);
    if (field) return;
    setSaving(true);
    setFailure(undefined);
    try {
      await onSave({ name, colors: draft.colors });
      onClose();
    } catch (error) {
      setFailure(error);
      setSaving(false);
    }
  }

  return (
    <FormDialog
      title={title}
      onClose={onClose}
      keep={saving || typing || !same(draft, start)}
      returnFocus={returnFocus}
    >
      <form
        ref={form}
        noValidate
        aria-label={title}
        className="flex flex-col gap-4"
        onSubmit={(e) => void submit(e)}
      >
        <div className="bg-surface border-border sticky -top-5 z-10 -mx-5 -mt-5 border-b px-5 pt-5 pb-3">
          <ThemeSample colors={draft.colors} />
        </div>
        <TextField
          label="Name"
          name="name"
          value={draft.name}
          autoComplete="off"
          error={NAME_ERRORS[brokenName ?? refusedName ?? ""]}
          onChange={(e) => {
            change({ name: e.target.value });
          }}
        />
        <ColorChoice
          colors={draft.colors}
          selected={selected}
          onSelect={(color) => {
            setSelected(color);
            setTyping(false);
          }}
        />
        <ColorFields
          key={`${selected} ${String(resets)}`}
          name={selected}
          color={draft.colors[selected]}
          error={atField?.text}
          onChange={(hex) => {
            change({ colors: { ...draft.colors, [selected]: hex } });
          }}
          onInvalid={setTyping}
        />
        <div role="status" className="flex flex-col gap-1 empty:hidden">
          {weak
            .filter((r) => r !== atField)
            .map((r) => (
              <p
                key={r.color}
                className={`flex items-start gap-1.5 text-[0.8125rem] ${r.refused ? "text-danger" : "text-warning"}`}
              >
                <AlertIcon size={16} className="mt-0.5" />
                {r.text}
              </p>
            ))}
        </div>
        {failure !== undefined && !refusedName && (
          <FormMessage>{failureText(failure, admin)}</FormMessage>
        )}
        <p className="text-muted text-[0.8125rem]">{note}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="ghost"
            className="mr-auto"
            disabled={saving || (same(draft, start) && !typing)}
            onClick={() => {
              change(start);
              setTyping(false);
              setTried({ times: 0, field: "" });
              setResets(resets + 1);
            }}
          >
            Reset
          </Button>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" disabled={saving}>
            Save theme
          </Button>
        </div>
      </form>
    </FormDialog>
  );
}

function failureText(error: unknown, admin: boolean): string {
  if (error instanceof TooManyThemes || fieldErrors(error).get("") === "maxItems") return FULL;
  if (error instanceof ApiError && error.status === 404)
    return "This theme was deleted in the meantime, in another tab or on another device, so nothing was saved.";
  return genericFailure(error, admin);
}
