import { useState } from "react";

import { motionMs } from "./timing";

const now = () => performance.now();

// useQuickly says that somebody is on the way somewhere: what they opened last (its key) followed within --motion-quick on what was open
// before. Then it is there at once, so quick steps through periods show numbers to read and not zeros.
export function useQuickly(key: string): boolean {
  const [step, setStep] = useState(() => ({ key, at: now(), quickly: false }));
  if (step.key === key) return step.quickly;
  const at = now();
  const quickly = at - step.at < motionMs("quick");
  setStep({ key, at, quickly });
  return quickly;
}
