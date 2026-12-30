import { TextField } from "../../components/form";

// ruleText is why the server refused a new password, by the rule of its 400 (ADR-0015).
function ruleText(rule: string | undefined): string | undefined {
  switch (rule) {
    case undefined:
      return undefined;
    case "required":
    case "minLength":
      return "At least 15 characters.";
    case "maxLength":
      return "At most 1,024 characters.";
    case "samePassword":
      return "This is your current password. Choose another one.";
    default:
      return "It has a character that can't be used. Try another password.";
  }
}

// NewPasswordFields are the two fields of a new admin password, on the setup page and in Settings: named password and repeat in their form. rule is the one that
// the server says it breaks; the form itself compares the two and says that they differ.
export function NewPasswordFields({
  password,
  repeat,
  rule,
  differs,
  onPassword,
  onRepeat,
}: {
  password: string;
  repeat: string;
  rule: string | undefined;
  differs: boolean;
  onPassword: (value: string) => void;
  onRepeat: (value: string) => void;
}) {
  return (
    <>
      <TextField
        label="New password"
        type="password"
        name="password"
        autoComplete="new-password"
        required
        value={password}
        error={ruleText(rule)}
        hint="15 to 1,024 characters."
        onChange={(e) => {
          onPassword(e.target.value);
        }}
      />
      <TextField
        label="Repeat the password"
        type="password"
        name="repeat"
        autoComplete="new-password"
        required
        value={repeat}
        error={differs ? "The two passwords differ." : undefined}
        onChange={(e) => {
          onRepeat(e.target.value);
        }}
      />
    </>
  );
}
