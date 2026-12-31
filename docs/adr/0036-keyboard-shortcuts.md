# 0036. Keyboard shortcuts

- **Status:** Accepted; amended 2026-12-31 (other keys for Rewind's kinds and the sections of Settings, after the owner had used them; asking about unsaved changes)
- **Date:** 2026-12-31

## Context

#39 asks for keyboard shortcuts with a central registry and a list of them in the app. Until now only Rewind had one, the left and right arrow keys, and nothing in the app said so.

Three things bound what a shortcut may do. WCAG 2.1.4 asks for a way to turn off shortcuts made of single characters: some voice control turns speech into key presses. Screen readers and browsers have keys of their own. And
a guest has no account, only a browser, and is told nothing about the admin's choices (ADR-0035 decided the same for themes).

## Decision

**One registry** (`web/src/shortcuts/registry.ts`) holds every shortcut: its key, the page it is for, its text, and which viewers have it. The one key listener of the page and the list that shows the shortcuts both read
it, so none can be missing from the list. No two on the same page have the same key, those of every page included; a test checks it. The keys are written there, in one test that lists them, and in the
[guide](../usage.md#keyboard-shortcuts), and nowhere else.

**What there is:**

- On every page a letter for each page of the navigation that the viewer has, and `?` for the list.
- On the overview left and right: the time frame, without Custom, which needs dates. In Rewind: the period.
- Shift with right and left: a longer or shorter kind of period in Rewind, in the order the page shows them.
- In Settings left and right: the previous or next section.
- Up and down are never a shortcut, so they keep scrolling.
- Nothing wraps around at an end.

**Letters go by the character typed,** not by the key's place, so they are where the keyboard's layout has them. `?` is the character too, whatever it takes to type it. Caps Lock makes no difference; Shift with a letter is no
shortcut. On a layout without Latin letters the letters don't work.

**None fires:**

- while the setting is off, or isn't known yet
- in a text or date field, a select or editable text
- with Ctrl, Alt or Meta held, or during text composition
- while a dialog or the period picker is open
- while a file is being uploaded: leaving the page would cancel an upload that may have run for minutes
- on the setup page: most pages only lead back to it until the setup is done, with what was typed gone
- when something on the page has used the key already
- again while a key is held down

The arrow keys also stay with a focused control that uses them: radio buttons, sliders, the heatmap, charts, menus. Shift with left and right stays with the browser while text is selected, since it extends the selection.

**An area that scrolls sideways** needs left and right for itself while it has the focus. The row of sections in Settings, on a phone, is the one exception: there left and right change the section, and the row scrolls until that
section is fully in view, so every part of it can still be reached with the keyboard. Outside dialogs there is no other such area. A test fails if one appears; where left and right are shortcuts, they must leave it alone.

**Esc and Enter are no shortcuts of ours.** Esc closes what is open, by the browser's dialogs and by the parts that open something. Enter presses the focused button or sends the form the focus is in. The list names both. No
listener confirms anything on Enter: that could start a restore or delete something.

**Unsaved changes.** A shortcut that leaves a settings form with unsaved changes asks first, as a click on the same link does (ADR-0005).

**Focus.** A letter focuses the navigation's link and clicks it, so everything after it is as after a click on that link. A section in Settings does the same with its link, because the page that may have had the focus is gone.
The time frame, the period and its kind leave the focus where it is, and a status line that is only read out says the new choice.

**They can be turned off,** by a switch in Settings › Appearance, on by default, for the admin and each guest separately:

- **The admin's** is the setting `keyboard_shortcuts` in the database, a boolean. It follows the admin to every device and is in the backup (ADR-0019). There is no migration, and it never bumps `db_generation` (ADR-0013).
- **A guest's** is in the browser's `localStorage`, and nowhere else.
- **A guest never learns the admin's:** its operations are the admin's, no answer to a guest says anything about it, and the admin's page doesn't keep a copy in the browser.
- **Until it is known, no shortcut works:** while the session or the admin's setting hasn't been answered, also when asking failed. A key must not do what somebody has turned off.

Off, Esc, Enter, Tab and the arrow keys inside a control work as before.

**The list** is one dialog for every page, grouped by page, with only what the viewer can use. `?` opens it, and a button on the About page. Off, `?` does nothing; the button still opens the list, which then says that the
shortcuts are off. It links to the switch either way. The button is there on phones too: whether a keyboard is connected can't be known, and phones and tablets can have one.

## Consequences

- Changing a key is one line in the registry, its line in the test, and the guide.
- **Accepted clashes.** In the reading mode of NVDA, JAWS and Narrator, single letters and the arrow keys belong to the screen reader: Cassetta doesn't get them, so nothing happens by accident, and they work once the reader passes
  keys on. A reading cursor in the page (F7) and Firefox's search while typing (off by default) lose the keys that are shortcuts; the switch gives them back. Browser extensions with keys of their own usually win.
- The backup's format stays 4 (ADR-0019), because 4 isn't released. 0.6 starts on the database and ignores the setting, as it does the themes (ADR-0029).
- One more request when the admin opens a page.
- The heatmap, the charts, the period picker and the dialogs keep their own keys, which aren't in the registry: they work only inside the control that has the focus.
