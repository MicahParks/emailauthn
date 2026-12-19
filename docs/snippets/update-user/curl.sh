curl https://auth.example.com/api/emailauthn.v1.UserService/UpdateUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
      "customClaims": {
        "role": "owner"
      },
      "blocked": true
    },
    "updateMask": "customClaims,blocked"
  }'
