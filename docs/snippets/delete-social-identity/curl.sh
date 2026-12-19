curl https://auth.example.com/api/emailauthn.v1.SocialIdentityService/DeleteSocialIdentity \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
  }'
