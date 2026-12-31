import { useCallback, useId, useRef, useState, type ReactNode } from "react";

import type { Schemas } from "../../api/client";
import { ApiError } from "../../api/errors";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useChooseTheme, useDeleteTheme, useSaveTheme, useThemes } from "../../api/themes";
import { FormDialog } from "../../components/Dialog";
import { FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { QueryView } from "../../components/ViewState";
import { AUTOMATIC_NAME } from "../../theme/builtin";
import { fileName, readThemeFile, themeFile, type FileProblem } from "../../theme/file";
import type { Colors } from "../../theme/colors";
import { MAX_OWN, newId, type OwnTheme } from "../../theme/own";
import { chooseHere, deleteHere, saveHere, useThemesHere } from "../../theme/page";
import { colorsOf } from "../../theme/stored";
import { ThemeEditor, TooManyThemes, type Draft } from "./ThemeEditor";
import { ThemeList } from "./ThemeList";
import { DELETED, FILE_ERRORS, FULL } from "./themeTexts";

// AppearanceCard is the viewer's theme (docs/design.md, Settings; ADR-0035): the admin's is on the server and follows them to every device, a guest's is their
// browser's.
export function AppearanceCard() {
  return useIsAdmin() ? <AdminThemes /> : <GuestThemes />;
}

function AdminThemes() {
  const themes = useThemes();
  return (
    <QueryView query={themes} label="your themes" skeleton={<AdminList />}>
      {(stored) => <AdminList themes={stored} />}
    </QueryView>
  );
}

function AdminList({ themes }: { themes?: Schemas["Themes"] }) {
  const here = useThemesHere();
  const choose = useChooseTheme();
  const save = useSaveTheme();
  const remove = useDeleteTheme();
  const [picked, setPicked] = useState<string>(); // until it is stored: the mutation says that it runs a moment after the click
  const stored = themes && (themes.active ?? here.choice); // until the first choice, the page has this browser's
  const local = stored === here.choice ? here.own.find((t) => t.id === stored) : undefined; // made here by a guest: theirs, so not on the admin's list
  return (
    <Themes
      chosen={picked ?? stored}
      own={themes?.own ?? []}
      colors={local?.colors}
      disabled={!themes}
      onChoose={(id) => {
        setPicked(id);
        choose.mutate(id, {
          onSettled: () => {
            setPicked(undefined);
          },
        });
      }}
      onSave={(id, draft) => save.mutateAsync({ id, ...draft })}
      onDelete={remove.mutateAsync}
      note="Your choice and your own themes are for you, on every device you sign in on. Guests choose for themselves."
      ownNote="For you, on every device you sign in on."
    >
      {local && picked === undefined && (
        <p className="text-sm wrap-anywhere">
          This page has the colors of {local.name}, a theme that was made in this browser without
          signing in, until you choose one.
        </p>
      )}
      {choose.isError && (
        <FormMessage>
          {choose.error instanceof ApiError && choose.error.status === 400
            ? `${DELETED}.`
            : genericFailure(choose.error, true)}
        </FormMessage>
      )}
    </Themes>
  );
}

function GuestThemes() {
  const { choice, own, kept } = useThemesHere();
  return (
    <Themes
      chosen={choice}
      own={own}
      onChoose={chooseHere}
      onSave={(id = newId(), draft) =>
        saveHere({ id, ...draft }) ? Promise.resolve() : Promise.reject(new TooManyThemes())
      }
      onDelete={(id) => {
        deleteHere(id);
        return Promise.resolve();
      }}
      note={
        kept
          ? "Your choice and your own themes are kept in this browser only."
          : "This browser keeps nothing for this site, so your choice and your own themes last until you leave the page."
      }
      ownNote={
        kept ? "Kept in this browser only." : "This browser won't keep it when you leave the page."
      }
    />
  );
}

// What the card has open: the editor for a new theme or one of one's own, or the question before one is deleted.
type Open =
  | { kind: "edit"; title: string; id?: string; start: Draft; imported?: boolean }
  | { kind: "delete"; theme: OwnTheme };

function Themes({
  chosen,
  own,
  colors,
  disabled = false,
  onChoose,
  onSave,
  onDelete,
  note,
  ownNote,
  children,
}: {
  chosen: string | undefined;
  own: readonly OwnTheme[];
  colors?: Colors | undefined; // the page's, when the chosen theme isn't on the list
  disabled?: boolean;
  onChoose: (id: string) => void;
  onSave: (id: string | undefined, draft: Draft) => Promise<unknown>;
  onDelete: (id: string) => Promise<unknown>;
  note: string;
  ownNote: string;
  children?: ReactNode;
}) {
  const name = useId();
  const labelId = `${name}-label`;
  const [open, setOpen] = useState<Open>();
  const opener = useRef<HTMLButtonElement>(null);
  const create = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);
  // Only what is open now: a request that is answered after its dialog was closed must not close the next one.
  const close = useCallback(() => {
    setOpen((now) => (now === open ? undefined : now));
  }, [open]);
  // What opened it may be gone with the theme it was for, or disabled as there are as many themes as there can be now.
  const returnFocus = useCallback(() => {
    const to =
      [opener.current, create.current].find((b) => b?.isConnected && !b.disabled) ??
      list.current?.querySelector<HTMLInputElement>("input:checked");
    to?.focus({ preventScroll: true });
  }, []);
  const show = (button: HTMLButtonElement, what: Open) => {
    opener.current = button;
    setOpen(what);
  };
  const full = own.length >= MAX_OWN;
  return (
    <Card title="Appearance" headingId="settings-appearance" id="appearance">
      <p id={labelId} className="mb-2 text-sm font-medium">
        Theme
      </p>
      <div ref={list} className="flex flex-col gap-3">
        <ThemeList
          name={name}
          labelId={labelId}
          chosen={chosen}
          own={own}
          disabled={disabled}
          onChoose={onChoose}
          actions={(theme) => (
            <div className="flex gap-2">
              <Button
                aria-label={`Edit ${theme.name}`}
                onClick={(e) => {
                  const { id, name: called, colors } = theme;
                  const start = { name: called, colors };
                  show(e.currentTarget, { kind: "edit", title: `Edit ${called}`, id, start });
                }}
              >
                Edit
              </Button>
              <Button
                aria-label={`Export ${theme.name}`}
                onClick={() => {
                  download(themeFile(theme), fileName(theme.name));
                }}
              >
                Export
              </Button>
              <Button
                aria-label={`Delete ${theme.name}`}
                onClick={(e) => {
                  show(e.currentTarget, { kind: "delete", theme });
                }}
              >
                Delete
              </Button>
            </div>
          )}
        />
        {children}
        <div className="flex flex-wrap items-center gap-3">
          <Button
            ref={create}
            disabled={disabled || full}
            onClick={(e) => {
              const start = {
                name: "",
                colors: colors ?? colorsOf(chosen ?? "", own, systemIsDark()),
              };
              show(e.currentTarget, { kind: "edit", title: "New theme", start });
            }}
          >
            New theme
          </Button>
          <ImportTheme
            disabled={disabled || full}
            onImport={(button, start) => {
              show(button, { kind: "edit", title: "Import theme", start, imported: true });
            }}
          />
          {full && <p className="text-muted text-sm">{FULL}</p>}
        </div>
        <p className="text-muted text-sm">{note}</p>
      </div>
      {open?.kind === "edit" && (
        <ThemeEditor
          title={open.title}
          start={open.start}
          imported={open.imported ?? false}
          note={ownNote}
          onSave={(draft) => onSave(open.id, draft)}
          onClose={close}
          returnFocus={returnFocus}
        />
      )}
      {open?.kind === "delete" && (
        <DeleteTheme
          theme={open.theme}
          chosen={open.theme.id === chosen}
          onDelete={onDelete}
          onClose={close}
          returnFocus={returnFocus}
        />
      )}
    </Card>
  );
}

// ImportTheme takes a theme's file into the editor, where it is saved like any other theme. The browser's file field is behind a button of the page's own.
function ImportTheme({
  disabled,
  onImport,
}: {
  disabled: boolean;
  onImport: (button: HTMLButtonElement, draft: Draft) => void;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState<FileProblem>();
  async function take(file: File) {
    setProblem(undefined);
    const read = await readThemeFile(file);
    if (typeof read === "string") setProblem(read);
    else if (button.current) onImport(button.current, read);
  }
  return (
    <>
      <Button
        ref={button}
        disabled={disabled}
        onClick={() => {
          field.current?.click();
        }}
      >
        Import theme
      </Button>
      <input
        ref={field}
        type="file"
        accept=".json,application/json"
        hidden
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = ""; // so that the same file can be taken again
          if (file) void take(file);
        }}
      />
      {problem && (
        <div className="order-last w-full">
          <FormMessage>{FILE_ERRORS[problem]}</FormMessage>
        </div>
      )}
    </>
  );
}

function download(file: Blob, name: string) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(file);
  a.download = name;
  a.click();
  setTimeout(() => {
    URL.revokeObjectURL(a.href); // not at once: Safari reads it later
  }, 10_000);
}

const systemIsDark = () =>
  typeof matchMedia === "function" && matchMedia("(prefers-color-scheme: dark)").matches;

function DeleteTheme({
  theme,
  chosen,
  onDelete,
  onClose,
  returnFocus,
}: {
  theme: OwnTheme;
  chosen: boolean;
  onDelete: (id: string) => Promise<unknown>;
  onClose: () => void;
  returnFocus: () => void;
}) {
  const admin = useIsAdmin();
  const [deleting, setDeleting] = useState(false);
  const [failure, setFailure] = useState<unknown>();
  async function confirm() {
    setDeleting(true);
    setFailure(undefined);
    try {
      await onDelete(theme.id);
      onClose();
    } catch (error) {
      if (error instanceof ApiError && error.status === 404)
        onClose(); // gone already
      else setFailure(error);
      setDeleting(false);
    }
  }
  return (
    <FormDialog
      title={`Delete ${theme.name}?`}
      onClose={onClose}
      keep={deleting}
      returnFocus={returnFocus}
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm">
          Its colors are gone then.
          {chosen && ` It is your current theme, so the page goes back to ${AUTOMATIC_NAME}.`}
        </p>
        {failure !== undefined && <FormMessage>{genericFailure(failure, admin)}</FormMessage>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="danger" disabled={deleting} onClick={() => void confirm()}>
            Delete theme
          </Button>
        </div>
      </div>
    </FormDialog>
  );
}
