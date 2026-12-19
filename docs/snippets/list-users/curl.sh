curl https://auth.example.com/api/emailauthn.v1.UserService/ListUsers \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "pageSize": 50,
    "emailContains": "@example.com"
  }'
