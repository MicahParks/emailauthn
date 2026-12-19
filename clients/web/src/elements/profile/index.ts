import type { ProfileSection } from "./context.js";
import { emailSection } from "./email.js";
import { passkeysSection } from "./passkeys.js";
import { passwordSection } from "./password.js";
import { sessionSection, sessionsSection } from "./sessions.js";
import { socialSection } from "./social.js";
import { twoStepSection } from "./two-step.js";

/** Every section the profile can show, by id. A section adds itself here. */
export const sections: Readonly<Record<string, ProfileSection>> = {
  email: emailSection,
  password: passwordSection,
  passkeys: passkeysSection,
  "two-step": twoStepSection,
  social: socialSection,
  sessions: sessionsSection,
  session: sessionSection,
};

/** The sections a profile shows when its `sections` attribute names none. */
export const defaultSections = ["email", "password", "passkeys", "two-step", "social", "sessions"];
