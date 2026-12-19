curl https://auth.example.com/api/emailauthn.v1.GroupService/CreateGroup \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "group": {
      "displayName": "Staff",
      "description": "Everyone at Example.",
      "autoJoin": "GROUP_AUTO_JOIN_DOMAINS",
      "autoJoinDomains": [
        "example.com"
      ]
    }
  }'
