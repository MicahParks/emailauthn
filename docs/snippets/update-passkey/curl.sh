curl https://auth.example.com/api/emailauthn.v1.PasskeyService/UpdatePasskey \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "passkey": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
      "displayName": "Work laptop"
    },
    "updateMask": "displayName"
  }'
