curl https://auth.example.com/api/emailauthn.v1.SessionService/RevokeSession \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."
  }'
