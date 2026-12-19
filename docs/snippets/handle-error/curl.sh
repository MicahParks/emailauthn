curl -s https://auth.example.com/api/emailauthn.v1.FlowService/AdvanceFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    "input": { "emailCode": "000000" }
  }' | jq -r '.details[0].debug.reason'
# CODE_INCORRECT
