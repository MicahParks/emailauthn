curl https://auth.example.com/api/emailauthn.v1.UserService/CreateUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": {
      "externalId": "usr_1042",
      "metadata": {
        "plan": "pro"
      },
      "customClaims": {
        "role": "admin"
      }
    },
    "email": "linus@example.com",
    "emailVerified": true
  }'
