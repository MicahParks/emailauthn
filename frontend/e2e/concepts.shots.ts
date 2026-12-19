import { admin, lastSegment, update } from "./api";
import { flip, openPage } from "./pages";
import { createUser } from "./scratch";
import { content, expect, productApi, section, signInWithCode, tall, test } from "./shots";

const DEVICES = {
  mac: {
    endUserIpAddress: "203.0.113.7",
    endUserAgent:
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
  },
  iphone: {
    endUserIpAddress: "198.51.100.24",
    endUserAgent:
      "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
  },
  windows: {
    endUserIpAddress: "192.0.2.51",
    endUserAgent:
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
  },
};

test("the Users page, a user's page and sessions, and the Groups page", async ({
  page,
  scratch,
  shoot,
}) => {
  const api = await productApi(scratch, "Backend");
  const group = async (displayName: string, description: string, autoJoin?: string) => {
    const { group } = await admin<{ group: { name: string } }>(
      scratch.admin,
      "ProjectGroupService/CreateProjectGroup",
      {
        parent: scratch.name,
        group: { displayName, description, ...(autoJoin ? { autoJoin } : {}) },
      },
    );
    return group.name;
  };
  await group("Everyone", "Every user, from sign-up on.", "GROUP_AUTO_JOIN_EVERYONE");
  const admins = await group("Admins", "Manage billing and the team.");
  const beta = await group("Beta testers", "See new features first.");

  const signIn = (email: string, device: (typeof DEVICES)[keyof typeof DEVICES]) =>
    signInWithCode(scratch, api, email, device);
  const create = async (email: string) => (await createUser(scratch, { email })).name;

  const margaret = await create("margaret@example.com");
  await admin(scratch.admin, "ProjectUserService/UpdateProjectUser", {
    user: { name: margaret, blocked: true },
    updateMask: "blocked",
  });
  const katherine = await create("katherine@example.com");
  const alan = await create("alan@example.com");
  const grace = await signIn("grace@example.com", DEVICES.windows);
  const ada = await signIn("ada@example.com", DEVICES.mac);
  await signIn("ada@example.com", DEVICES.iphone);
  await admin(scratch.admin, "ProjectUserService/UpdateProjectUser", {
    user: { name: ada, displayName: "Ada Lovelace", externalId: "cus_1815" },
    updateMask: "displayName,externalId",
  });
  await admin(scratch.admin, "ProjectGroupService/AddProjectGroupMembers", {
    group: admins,
    users: [ada, grace],
  });
  await admin(scratch.admin, "ProjectGroupService/AddProjectGroupMembers", {
    group: beta,
    users: [ada, alan, katherine],
  });
  const { sessions } = await admin<{ sessions: { name: string; userAgent: string }[] }>(
    scratch.admin,
    "ProjectUserService/ListProjectUserSessions",
    { parent: ada },
  );
  const old = sessions.find((session) => session.userAgent === DEVICES.mac.endUserAgent)!;
  await signIn("ada@example.com", DEVICES.mac);
  await admin(scratch.admin, "ProjectUserService/RevokeProjectUserSessions", { name: old.name });
  await api.dispose();

  await openPage(page, scratch.path("/users"));
  await expect(page.getByRole("table", { name: "Users" }).locator("tbody tr")).toHaveCount(5);
  await shoot(await content(page), "concepts/users/users");

  await openPage(page, scratch.path(`/users/${lastSegment(ada)}`));
  await expect(page.getByRole("table", { name: "Sessions" }).locator("tbody tr")).toHaveCount(2);
  await tall(page);
  await shoot(await content(page, 5), "concepts/users/user");
  const sessionsCard = section(page, "Sessions");
  await flip(sessionsCard, "Show ended");
  await expect(sessionsCard.locator("tbody tr")).toHaveCount(3);
  await shoot(sessionsCard, "concepts/sessions/sessions");

  await page.setViewportSize({ width: 1280, height: 900 });
  await openPage(page, scratch.path("/groups"));
  await expect(page.getByRole("table", { name: "Groups" }).locator("tbody tr")).toHaveCount(3);
  await shoot(await content(page), "concepts/groups/groups");
});

test("the Settings page, the API keys page, its endpoints, and the Signing keys page", async ({
  page,
  scratch,
  shoot,
}) => {
  await update(scratch, "project", {
    redirectUris: ["https://app.example.com/callback"],
    allowedOrigins: ["https://app.example.com"],
  });
  for (const [displayName, kind] of [
    ["Backend", "API_KEY_KIND_SECRET"],
    ["Web app", "API_KEY_KIND_PUBLISHABLE"],
  ]) {
    await admin(scratch.admin, "ApiKeyService/CreateApiKey", {
      parent: scratch.name,
      apiKey: { displayName, kind },
    });
  }
  await admin(scratch.admin, "SigningKeyService/RotateSigningKey", {
    parent: scratch.name,
    algorithm: "SIGNING_KEY_ALGORITHM_ES256",
  });

  await openPage(page, scratch.path("/settings"));
  await tall(page);
  await shoot(
    [page.locator("main > header"), page.locator("main > form")],
    "concepts/projects/settings",
  );

  await page.setViewportSize({ width: 1280, height: 900 });
  await openPage(page, scratch.path("/keys"));
  await expect(page.getByRole("table", { name: "API keys" })).toContainText("Web app");
  await shoot(section(page, "Keys"), "concepts/api-keys/keys");
  const endpoints = section(page, "Endpoints");
  await shoot(endpoints, "integrate/verify-tokens/endpoints");
  await shoot(endpoints, "concepts/access-tokens/endpoints");

  await openPage(page, scratch.path("/signing-keys"));
  await expect(page.getByRole("table", { name: "Signing keys" }).locator("tbody tr")).toHaveCount(
    2,
  );
  await tall(page);
  const keys = await content(page);
  await shoot(keys, "integrate/verify-tokens/signing-keys");
  await shoot(keys, "concepts/access-tokens/signing-keys");
});
