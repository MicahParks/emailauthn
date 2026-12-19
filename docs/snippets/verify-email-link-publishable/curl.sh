curl https://auth.example.com/api/emailauthn.v1.FlowService/VerifyEmailLink \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "linkToken": "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
  }'
