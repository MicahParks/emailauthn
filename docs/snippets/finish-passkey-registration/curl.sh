curl https://auth.example.com/api/emailauthn.v1.PasskeyService/FinishPasskeyRegistration \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "registration": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
    "credential": "{\"id\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"rawId\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uY3JlYXRlIi...\",\"attestationObject\":\"o2NmbXRkbm9uZWdhdHRTdG10oGhhdXRoRGF0YV...\"}}"
  }'
