curl https://auth.example.com/api/emailauthn.v1.GroupService/UpdateGroup \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "group": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
      "description": "Everyone employed by Example."
    },
    "updateMask": "description"
  }'
