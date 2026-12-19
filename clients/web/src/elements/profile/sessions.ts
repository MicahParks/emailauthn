import { format } from "../../core/i18n/index.js";
import type { SessionManager } from "../../core/session.js";
import type { Session } from "../../core/wire.js";
import { device, h } from "../dom.js";
import type { ProfileSection } from "./context.js";
import { action, badge, entry, line, listed, when } from "./controls.js";

/** Signs this device out; the profile shows the `signed-out` slot once the session says so. */
function signOut(session: SessionManager): Promise<void> {
  return session.signOut().catch((error: unknown) => {
    console.error("<emailauthn-user-profile>: sign-out failed", error);
  });
}

export const sessionsSection = listed<Session[]>({
  id: "sessions",
  title: (text) => text.profileSessions,
  load: ({ account }) => account.sessions(),
  render: (context, sessions) => {
    const { text, locale, account, session } = context;
    const own = session.getState().sessionName;
    return [
      h(
        "ul",
        { class: "list", part: "list" },
        ...sessions.map((one) => {
          const current = one.current === true || (own !== null && one.name === own);
          const name = device(one.userAgent ?? "") || text.unknownDevice;
          const active = when(one.lastRefreshTime ?? one.createTime, locale);
          const about = [one.ipAddress, active && format(text.lastActive, { date: active })];
          return entry(
            [h("span", { class: "ellipsis" }, name), current && badge(text.profileSession, "good")],
            about.filter(Boolean).join(" · "),
            [
              current
                ? action(text.signOut, "", () => signOut(session)).element
                : action(text.signOut, name, () =>
                    context.change(() => account.revokeSession(one.name ?? ""), text.removed),
                  ).element,
            ],
          );
        }),
      ),
      sessions.length > 1 &&
        action(text.signOutOthers, "", () => context.change(account.revokeOtherSessions, text.changesSaved), "outline")
          .element,
    ];
  },
});

/** The device's own session alone, for a profile that lists no others. */
export const sessionSection: ProfileSection = {
  id: "session",
  title: (text) => text.profileSession,
  render: ({ text, session }) => [
    line(text.profileSessionText, action(text.signOut, "", () => signOut(session), "outline").element),
  ],
};
