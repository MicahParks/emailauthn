curl https://auth.example.com/api/emailauthn.v1.UserService/LookupUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "ada@example.com"
  }'
