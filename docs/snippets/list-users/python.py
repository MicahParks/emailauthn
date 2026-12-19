from emailauthn.v1.user_service_pb import ListUsersRequest

response = client.users.list_users(
    ListUsersRequest(page_size=50, email_contains="@example.com")
)
for user in response.users:
    print(user.name, user.email)
