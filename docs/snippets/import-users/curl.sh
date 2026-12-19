curl https://auth.example.com/api/emailauthn.v1.UserService/ImportUsers \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "users": [
      {
        "emails": [
          {
            "address": "grace@example.com",
            "verified": true,
            "primary": true
          }
        ],
        "externalId": "auth0|64f1c2a9e1b2",
        "displayName": "Grace Hopper",
        "passwordHash": {
          "algorithm": "PASSWORD_HASH_ALGORITHM_BCRYPT",
          "encoded": "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
        }
      }
    ]
  }'
