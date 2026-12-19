import { GroupAutoJoin } from "emailauthn";

const { group } = await client.groups.createGroup({
  group: {
    displayName: "Staff",
    description: "Everyone at Example.",
    autoJoin: GroupAutoJoin.DOMAINS,
    autoJoinDomains: ["example.com"],
  },
});
console.log(group?.name);
